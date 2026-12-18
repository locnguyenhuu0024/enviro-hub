#include <unity.h>

#include <cmath>
#include <filesystem>
#include <fstream>
#include <stdexcept>
#include <string>
#include <vector>

#include <ArduinoJson.h>
#include "core/core.h"
#include "network/link.h"
#include "sensors/sampler.h"

using namespace enviro;

void setUp() {}
void tearDown() {}

namespace {
const Boot boot{"drybox-001", "Boot1234", 7};
const Health health{-62, 123456, 32768};
const SampleTime synced{true, 1797508800};  // 2026-12-17T12:00:00Z

void qualityBoundaries() {
    TEST_ASSERT_TRUE(dhtReadings(25, 19.9, true, false)[1].quality == Quality::OutOfRange);
    TEST_ASSERT_TRUE(dhtReadings(25, 20, true, false)[1].quality == Quality::Good);
    TEST_ASSERT_TRUE(dhtReadings(25, 90, true, false)[1].quality == Quality::Good);
    TEST_ASSERT_TRUE(dhtReadings(25, 90.1, true, false)[1].quality == Quality::OutOfRange);
    TEST_ASSERT_TRUE(dhtReadings(0, 0, true, false)[0].quality == Quality::SensorError);
    TEST_ASSERT_TRUE(dhtReadings(25, 30, true, true)[0].quality == Quality::Uncertain);
    TEST_ASSERT_TRUE(dhtReadings(-0.1, 30, true, false)[0].quality == Quality::OutOfRange);
    TEST_ASSERT_TRUE(dhtReadings(50, 30, true, false)[0].quality == Quality::Good);
    TEST_ASSERT_TRUE(dhtReadings(50.1, 30, true, false)[0].quality == Quality::OutOfRange);
    TEST_ASSERT_FALSE(dhtReadings(25, -0.1, true, false)[1].value.has_value());
    TEST_ASSERT_FALSE(dhtReadings(25, 100.1, true, false)[0].value.has_value());
    TEST_ASSERT_FALSE(dhtReadings(25, 50, false, true)[0].value.has_value());
    TEST_ASSERT_FALSE(dhtReadings(NAN, 50, true, false)[0].value.has_value());
}

void uptimePastMillisWrap() {
    TEST_ASSERT_EQUAL_UINT32(4294968, uptimeSeconds(4294968000ULL));
    TEST_ASSERT_EQUAL_UINT32(UINT32_MAX, uptimeSeconds(UINT64_MAX));
}

void rssiValidity() {
    TEST_ASSERT_FALSE(validRssi(31));
    TEST_ASSERT_FALSE(validRssi(-128));
    TEST_ASSERT_TRUE(validRssi(-127));
    TEST_ASSERT_TRUE(validRssi(0));
}

JsonDocument parse(const std::string& input) {
    JsonDocument json;
    TEST_ASSERT_FALSE(deserializeJson(json, input));
    return json;
}

std::ifstream openFixture(const char* filename) {
    namespace fs = std::filesystem;
    std::ifstream input(fs::path(FIXTURE_DIR) / filename);
    if (input.is_open()) return input;

    const auto source = fs::absolute(__FILE__);
    return std::ifstream(source.parent_path() / "../../../protocol/fixtures/valid" / filename);
}

JsonDocument fixture(const char* filename) {
    auto input = openFixture(filename);
    TEST_ASSERT_TRUE_MESSAGE(input.is_open(), filename);
    JsonDocument json;
    TEST_ASSERT_FALSE_MESSAGE(deserializeJson(json, input), filename);
    return json;
}

void assertGolden(const char* filename, const std::string& payload) {
    std::string canonical;
    serializeJson(fixture(filename), canonical);
    TEST_ASSERT_EQUAL_STRING_MESSAGE(canonical.c_str(), payload.c_str(), filename);
}

void checkRegistry(const std::string& payload) {
    const auto registry = fixture("../../metric_types.json");
    const auto telemetry = parse(payload);
    for (JsonObjectConst metric : telemetry["metrics"].as<JsonArrayConst>()) {
        bool found = false;
        for (JsonObjectConst entry : registry.as<JsonArrayConst>()) {
            if (entry["key"] == metric["type"] && entry["canonical_unit"] == metric["unit"]) {
                found = true;
            }
        }
        TEST_ASSERT_TRUE(found);
    }
}

void telemetryGoldens() {
    auto readings = dhtReadings(24.26, 45.54, true, false);
    std::string payload;
    TEST_ASSERT_TRUE(telemetryPayload(boot, 12, synced, "dht11", readings.data(), readings.size(), health, payload));
    assertGolden("telemetry__fw-dht11-good.json", payload);
    checkRegistry(payload);

    readings = dhtReadings(NAN, NAN, false, false);
    TEST_ASSERT_TRUE(telemetryPayload(boot, 13, synced, "dht11", readings.data(), readings.size(), health, payload));
    assertGolden("telemetry__fw-dht11-sensor-error.json", payload);

    readings = dhtReadings(24.26, 45.54, true, false);
    TEST_ASSERT_TRUE(telemetryPayload(boot, 14, {false, synced.epochSeconds}, "dht11",
                                     readings.data(), readings.size(), {31, 123456, 32768}, payload));
    assertGolden("telemetry__fw-dht11-unsynced.json", payload);

    readings = dhtReadings(24.26, 15, true, false);
    TEST_ASSERT_TRUE(telemetryPayload(boot, 15, synced, "dht11", readings.data(), readings.size(), health, payload));
    assertGolden("telemetry__fw-dht11-out-of-range.json", payload);
}

void otherGoldens() {
    std::string payload;
    TEST_ASSERT_TRUE(heartbeatPayload(boot, synced, health.uptimeMillis, payload));
    assertGolden("heartbeat__fw-dht11.json", payload);
    TEST_ASSERT_TRUE(metadataPayload(boot, "nodemcuv2", "0.1.0", payload));
    assertGolden("metadata__fw-dht11.json", payload);
    TEST_ASSERT_TRUE(statusPayload(boot, true, nullptr, payload));
    assertGolden("status__fw-online.json", payload);
    TEST_ASSERT_TRUE(statusPayload(boot, false, "connection lost", payload));
    assertGolden("status__fw-lwt.json", payload);
}

void wireBoundaries() {
    std::string payload;
    Reading readings[] = {{"temperature", "Cel", NAN, Quality::Good},
                          {"humidity", "%RH", INFINITY, Quality::Uncertain}};
    TEST_ASSERT_TRUE(telemetryPayload(boot, 0, {false, 1}, "dht11", readings, 2, {31, UINT64_MAX, 0}, payload));
    auto json = parse(payload);
    TEST_ASSERT_TRUE(json["timestamp"].isUnbound());
    TEST_ASSERT_TRUE(json["health"]["rssi"].isUnbound());
    TEST_ASSERT_EQUAL_UINT32(UINT32_MAX, json["health"]["uptime_sec"].as<uint32_t>());
    for (JsonObjectConst metric : json["metrics"].as<JsonArrayConst>()) {
        TEST_ASSERT_FALSE(metric["value"].isUnbound());
        TEST_ASSERT_TRUE(metric["value"].isNull());
        TEST_ASSERT_EQUAL_STRING("sensor_error", metric["quality"].as<const char*>());
    }
    readings[1] = readings[0];
    TEST_ASSERT_FALSE(telemetryPayload(boot, 0, synced, "dht11", readings, 2, health, payload));
    const std::string tooLong(1024, 'x');
    TEST_ASSERT_FALSE(metadataPayload(boot, tooLong.c_str(), "0.1.0", payload));
    TEST_ASSERT_TRUE(payload.empty());
    TEST_ASSERT_TRUE(heartbeatPayload(boot, {false, 1}, 0, payload));
    TEST_ASSERT_TRUE(parse(payload)["timestamp"].isUnbound());
}

void timeAndConfiguration() {
    char utc[21];
    TEST_ASSERT_TRUE(formatUtc(0, utc));
    TEST_ASSERT_EQUAL_STRING("1970-01-01T00:00:00Z", utc);
    TEST_ASSERT_TRUE(formatUtc(1709164800, utc));
    TEST_ASSERT_EQUAL_STRING("2024-02-29T00:00:00Z", utc);
    TEST_ASSERT_FALSE(formatUtc(INT64_MAX, utc));
    TEST_ASSERT_TRUE(isPlaceholder("<SET_BY_USER>"));
    TEST_ASSERT_FALSE(isPlaceholder("pool.ntp.org"));
}

void backoffBoundaries() {
    const uint32_t expected[] = {1000, 2000, 4000, 8000, 16000, 32000, 60000};
    Backoff backoff;
    for (auto cap : expected) {
        TEST_ASSERT_EQUAL_UINT32(cap, backoff.next(UINT32_MAX));
    }
    TEST_ASSERT_EQUAL_UINT32(60000, backoffCap(UINT32_MAX));
    TEST_ASSERT_EQUAL_UINT32(0, backoff.next(0));
    backoff.reset();
    TEST_ASSERT_EQUAL_UINT32(1000, backoff.next(UINT32_MAX));
}

void outboxFifo() {
    Outbox outbox;
    TEST_ASSERT_NULL(outbox.peek());
    TEST_ASSERT_FALSE(outbox.ack(0));
    for (uint32_t sequence = 0; sequence <= 360; ++sequence) {
        outbox.push({sequence, sequence, 24.5f, 32.5f, Quality::Good, Quality::Good, sequence % 2 != 0});
    }
    TEST_ASSERT_EQUAL_UINT32(360, outbox.size());
    TEST_ASSERT_EQUAL_UINT32(1, outbox.dropped());
    TEST_ASSERT_FALSE(outbox.ack(0));  // Delayed PUBACK for the dropped sample.
    for (uint32_t sequence = 1; sequence <= 360; ++sequence) {
        const auto* front = outbox.peek();
        TEST_ASSERT_NOT_NULL(front);
        TEST_ASSERT_EQUAL_UINT32(sequence, front->sequence);
        TEST_ASSERT_EQUAL_INT64(sequence, front->epochSeconds);
        TEST_ASSERT_EQUAL(sequence % 2, front->synced);
        TEST_ASSERT_EQUAL_PTR(front, outbox.peek());
        TEST_ASSERT_FALSE(outbox.ack(sequence + 1));
        TEST_ASSERT_TRUE(outbox.ack(sequence));
    }
    TEST_ASSERT_NULL(outbox.peek());
}

class MemoryStore : public IKvStore {
public:
    ReadResult read(Slot slot, BootRecord& record) override {
        auto index = static_cast<unsigned>(slot);
        record = records[index];
        return states[index];
    }

    bool write(Slot slot, const BootRecord& record) override {
        writes.push_back(slot);
        auto index = static_cast<unsigned>(slot);
        if (fail || (failSlot && *failSlot == slot)) return false;
        records[index] = record;
        states[index] = ReadResult::Present;
        if (cutSlot && *cutSlot == slot) {
            if (tearOnCut) records[index][0] ^= 1;
            throw std::runtime_error("power cut");
        }
        if (damageWrites > 0) {
            --damageWrites;
            records[index][0] ^= 1;
        }
        return true;
    }

    void corrupt(Slot slot) { records[static_cast<unsigned>(slot)][0] ^= 1; }

    BootRecord records[2]{};
    ReadResult states[2]{ReadResult::Absent, ReadResult::Absent};
    std::vector<Slot> writes;
    std::optional<Slot> failSlot;
    bool fail = false;
    std::optional<Slot> cutSlot;
    bool tearOnCut = true;
    unsigned damageWrites = 0;
};

void bootNormalAndTornWrite() {
    MemoryStore store;
    TEST_ASSERT_EQUAL_UINT32(1, advanceBootCounter(store).counter);
    TEST_ASSERT_EQUAL_UINT32(2, advanceBootCounter(store).counter);
    store.cutSlot = Slot::A;
    try {
        advanceBootCounter(store);
        TEST_FAIL_MESSAGE("power cut was not injected");
    } catch (const std::runtime_error&) {
        store.cutSlot.reset();
    }
    store.writes.clear();
    TEST_ASSERT_EQUAL_UINT32(4, advanceBootCounter(store).counter);
    TEST_ASSERT_EQUAL_UINT32(2, store.writes.size());
    TEST_ASSERT_TRUE(store.writes[0] == Slot::A);
    TEST_ASSERT_TRUE(store.writes[1] == Slot::B);
    store.corrupt(Slot::B);
    store.writes.clear();
    TEST_ASSERT_EQUAL_UINT32(6, advanceBootCounter(store).counter);
    TEST_ASSERT_EQUAL_UINT32(2, store.writes.size());
    TEST_ASSERT_TRUE(store.writes[0] == Slot::B);
    TEST_ASSERT_TRUE(store.writes[1] == Slot::A);
    TEST_ASSERT_EQUAL_UINT32(7, advanceBootCounter(store).counter);
}

void cutBeforeVerificationAndDuringRepair() {
    MemoryStore store;
    advanceBootCounter(store);
    TEST_ASSERT_EQUAL_UINT32(2, advanceBootCounter(store).counter);
    store.cutSlot = Slot::A;
    store.tearOnCut = false;
    try {
        advanceBootCounter(store);
        TEST_FAIL_MESSAGE("power cut was not injected");
    } catch (const std::runtime_error&) {
        store.cutSlot.reset();
    }
    TEST_ASSERT_EQUAL_UINT32(4, advanceBootCounter(store).counter);

    store.corrupt(Slot::B);
    store.cutSlot = Slot::A;  // Invalid B is written before the only valid A.
    store.tearOnCut = true;
    try {
        advanceBootCounter(store);
        TEST_FAIL_MESSAGE("repair power cut was not injected");
    } catch (const std::runtime_error&) {
        store.cutSlot.reset();
    }
    TEST_ASSERT_EQUAL_UINT32(7, advanceBootCounter(store).counter);
}

void newestCorruptionAndRepeatedRepair() {
    MemoryStore store;
    TEST_ASSERT_EQUAL_UINT32(1, advanceBootCounter(store).counter);
    TEST_ASSERT_EQUAL_UINT32(2, advanceBootCounter(store).counter);
    uint32_t lastIssued = 2;
    for (unsigned bootIndex = 0; bootIndex < 5; ++bootIndex) {
        store.corrupt(Slot::B);
        const auto result = advanceBootCounter(store);
        TEST_ASSERT_TRUE_MESSAGE(result.counter > lastIssued, "repair repeated an issued boot counter");
        TEST_ASSERT_EQUAL_UINT32(3 + 2 * bootIndex, result.counter);
        TEST_ASSERT_NULL(result.reason);
        lastIssued = result.counter;
    }
}

void bootResetAndPersistentFailure() {
    MemoryStore store;
    advanceBootCounter(store);
    advanceBootCounter(store);
    store.corrupt(Slot::A);
    store.corrupt(Slot::B);
    const auto reset = advanceBootCounter(store);
    TEST_ASSERT_EQUAL_UINT32(1, reset.counter);
    TEST_ASSERT_EQUAL_STRING("boot_counter_reset", reset.reason);
    TEST_ASSERT_EQUAL_UINT32(2, advanceBootCounter(store).counter);
    store.writes.clear();
    store.fail = true;
    auto unpersisted = advanceBootCounter(store);
    TEST_ASSERT_EQUAL_UINT32(4, unpersisted.counter);
    TEST_ASSERT_EQUAL_STRING("boot_counter_unpersisted", unpersisted.reason);
    TEST_ASSERT_EQUAL_UINT32(4, store.writes.size());
    store.fail = false;
    const auto formatted = advanceBootCounter(store, true);
    TEST_ASSERT_EQUAL_UINT32(1, formatted.counter);
    TEST_ASSERT_EQUAL_STRING("boot_counter_reset", formatted.reason);
    TEST_ASSERT_EQUAL_UINT32(2, advanceBootCounter(store).counter);
}

void failedRepairPreservesOnlyValidSlot() {
    MemoryStore store;
    TEST_ASSERT_EQUAL_UINT32(1, advanceBootCounter(store).counter);
    TEST_ASSERT_TRUE(store.write(Slot::B, encodeBootRecord(2)));
    store.corrupt(Slot::B);
    store.writes.clear();
    store.damageWrites = 4;
    store.cutSlot = Slot::A;

    BootAdvance unpersisted{};
    try {
        unpersisted = advanceBootCounter(store);
    } catch (const std::runtime_error&) {
        TEST_FAIL_MESSAGE("repair touched the only valid slot without a verified peer");
    }
    TEST_ASSERT_EQUAL_UINT32(4, store.writes.size());
    for (const auto slot : store.writes) {
        TEST_ASSERT_TRUE(slot == Slot::B);
    }
    TEST_ASSERT_EQUAL_UINT32(3, unpersisted.counter);
    TEST_ASSERT_EQUAL_STRING("boot_counter_unpersisted", unpersisted.reason);

    store.cutSlot.reset();
    const auto recovered = advanceBootCounter(store);
    TEST_ASSERT_EQUAL_UINT32(3, recovered.counter);
    TEST_ASSERT_NULL(recovered.reason);
}

void bootReadbackAndSaturation() {
    MemoryStore store;
    store.damageWrites = 1;
    TEST_ASSERT_EQUAL_UINT32(1, advanceBootCounter(store).counter);
    TEST_ASSERT_EQUAL_UINT32(2, store.writes.size());

    store.write(Slot::A, encodeBootRecord(UINT32_MAX - 1));
    TEST_ASSERT_EQUAL_UINT32(UINT32_MAX, advanceBootCounter(store).counter);
    TEST_ASSERT_EQUAL_UINT32(UINT32_MAX, advanceBootCounter(store).counter);
    store.corrupt(Slot::B);
    store.failSlot = Slot::A;
    const auto partial = advanceBootCounter(store);
    TEST_ASSERT_EQUAL_UINT32(UINT32_MAX, partial.counter);
    TEST_ASSERT_EQUAL_STRING("boot_counter_unpersisted", partial.reason);
}

class FakeLink : public LinkIo {
public:
    uint64_t now() override { return clock; }
    uint32_t random() override { return UINT32_MAX; }
    bool wifiReady() override { return wifi; }
    void startWifi() override { ++wifiStarts; }
    void stopWifi() override { wifi = false; }
    ConnectResult connectMqtt() override { ++mqttStarts; return ConnectResult::Connected; }
    bool pollMqtt() override { return true; }
    void abortMqtt() override {}
    bool publish(Message message, const Sample* sample) override {
        messages.push_back(message);
        if (sample) sequences.push_back(sample->sequence);
        return sample ? ack : announce;
    }
    void reportPlaceholder() override { ++reports; }
    void restart() override { ++restarts; }

    uint64_t clock = 0;
    bool wifi = true;
    bool ack = false;
    bool announce = true;
    unsigned wifiStarts = 0;
    unsigned mqttStarts = 0;
    unsigned reports = 0;
    unsigned restarts = 0;
    std::vector<Message> messages;
    std::vector<uint32_t> sequences;
};

void linkAnnouncesBeforeDraining() {
    FakeLink io;
    Outbox outbox;
    outbox.push({123, 4, 25, 30, Quality::Good, Quality::Good, false});
    Link link(io, outbox, false);
    io.announce = false;
    for (int i = 0; i < 5; ++i) link.tick();
    TEST_ASSERT_EQUAL_UINT32(1, io.messages.size());
    TEST_ASSERT_TRUE(io.messages[0] == Message::Metadata);
    io.announce = true;
    io.clock = 1000;
    for (int i = 0; i < 6; ++i) link.tick();
    TEST_ASSERT_EQUAL_UINT32(4, io.messages.size());
    TEST_ASSERT_TRUE(io.messages[1] == Message::Metadata);
    TEST_ASSERT_TRUE(io.messages[2] == Message::Online);
    TEST_ASSERT_TRUE(io.messages[3] == Message::Telemetry);
}

void linkKeepsSampleUntilAck() {
    FakeLink io;
    Outbox outbox;
    for (uint32_t i = 0; i <= 12; ++i) {
        outbox.push({123, i, 25, 30, Quality::Good, Quality::Good, true});
    }
    Link link(io, outbox, false);
    for (int i = 0; i < 6; ++i) link.tick();
    TEST_ASSERT_EQUAL_UINT32(1, io.sequences.size());
    TEST_ASSERT_EQUAL_UINT32(13, outbox.size());
    io.ack = true;
    io.clock = 1000;
    for (int i = 0; i < 5; ++i) link.tick();
    TEST_ASSERT_TRUE(io.sequences.size() >= 2);
    TEST_ASSERT_EQUAL_UINT32(0, io.sequences[1]);
    const auto before = outbox.size();
    link.tick();
    TEST_ASSERT_TRUE(before - outbox.size() <= 10);
    for (int i = 0; i < 13; ++i) link.tick();
    TEST_ASSERT_EQUAL_UINT32(0, outbox.size());
    TEST_ASSERT_EQUAL_UINT32(14, io.sequences.size());
    for (uint32_t i = 0; i <= 12; ++i) TEST_ASSERT_EQUAL_UINT32(i, io.sequences[i + 1]);
}

void placeholderStaysOffline() {
    FakeLink io;
    io.wifi = false;
    Outbox outbox;
    Link link(io, outbox, true);
    for (auto t : {0ULL, 9999ULL, 10000ULL, 20000ULL, 3610000ULL}) {
        io.clock = t;
        link.tick();
    }
    TEST_ASSERT_EQUAL_UINT32(4, io.reports);
    TEST_ASSERT_EQUAL_UINT32(0, io.wifiStarts);
    TEST_ASSERT_EQUAL_UINT32(0, io.mqttStarts);
    TEST_ASSERT_EQUAL_UINT32(0, io.restarts);
}

void linkRestartsAfterSessionOutage() {
    FakeLink io;
    io.wifi = false;
    Outbox outbox;
    Link link(io, outbox, false);
    link.tick();
    TEST_ASSERT_EQUAL_UINT32(1, io.wifiStarts);
    io.clock = 3599999;
    link.tick();
    TEST_ASSERT_EQUAL_UINT32(0, io.restarts);
    io.clock = 3600000;
    link.tick();
    TEST_ASSERT_EQUAL_UINT32(1, io.restarts);
}

class FakeDht : public ISensor {
public:
    Readings read(bool first) override {
        ++calls;
        return dhtReadings(24, 35, works, first);
    }
    unsigned calls = 0;
    bool works = false;
};

void samplerRetainsQualityAndSampleTime() {
    FakeDht sensor;
    Outbox outbox;
    Sampler sampler(sensor, outbox);
    sampler.tick(0, {false, 0});
    TEST_ASSERT_EQUAL_UINT32(1, sensor.calls);
    sampler.tick(2099, {false, 0});
    TEST_ASSERT_EQUAL_UINT32(1, sensor.calls);
    TEST_ASSERT_NULL(outbox.peek());
    sensor.works = true;
    sampler.tick(2100, synced);
    TEST_ASSERT_EQUAL_UINT32(2, sensor.calls);
    const auto* first = outbox.peek();
    TEST_ASSERT_NOT_NULL(first);
    TEST_ASSERT_EQUAL_UINT32(0, first->sequence);
    TEST_ASSERT_TRUE(first->temperatureQuality == Quality::Uncertain);
    TEST_ASSERT_TRUE(first->humidityQuality == Quality::Uncertain);
    TEST_ASSERT_TRUE(first->synced);
    TEST_ASSERT_EQUAL_INT64(synced.epochSeconds, first->epochSeconds);
    TEST_ASSERT_TRUE(outbox.ack(0));
    sensor.works = false;
    sampler.tick(59999, synced);
    TEST_ASSERT_EQUAL_UINT32(2, sensor.calls);
    sampler.tick(60000, {false, 0});
    sampler.tick(62100, {false, 0});
    const auto* second = outbox.peek();
    TEST_ASSERT_NOT_NULL(second);
    TEST_ASSERT_EQUAL_UINT32(1, second->sequence);
    TEST_ASSERT_FALSE(second->synced);
    TEST_ASSERT_TRUE(second->temperatureQuality == Quality::SensorError);
    TEST_ASSERT_TRUE(second->humidityQuality == Quality::SensorError);
}
}  // namespace

int main() {
    UNITY_BEGIN();
    RUN_TEST(qualityBoundaries);
    RUN_TEST(uptimePastMillisWrap);
    RUN_TEST(rssiValidity);
    RUN_TEST(telemetryGoldens);
    RUN_TEST(otherGoldens);
    RUN_TEST(wireBoundaries);
    RUN_TEST(timeAndConfiguration);
    RUN_TEST(backoffBoundaries);
    RUN_TEST(outboxFifo);
    RUN_TEST(bootNormalAndTornWrite);
    RUN_TEST(cutBeforeVerificationAndDuringRepair);
    RUN_TEST(newestCorruptionAndRepeatedRepair);
    RUN_TEST(bootResetAndPersistentFailure);
    RUN_TEST(failedRepairPreservesOnlyValidSlot);
    RUN_TEST(bootReadbackAndSaturation);
    RUN_TEST(linkAnnouncesBeforeDraining);
    RUN_TEST(linkKeepsSampleUntilAck);
    RUN_TEST(placeholderStaysOffline);
    RUN_TEST(linkRestartsAfterSessionOutage);
    RUN_TEST(samplerRetainsQualityAndSampleTime);
    return UNITY_END();
}
