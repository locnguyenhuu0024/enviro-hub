#include <Arduino.h>

#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <optional>

#include "board/board.h"
#include "network/mqtt_connection.h"
#include "network/ntp_clock.h"
#include "node_config.h"
#include "sensors/dht11.h"
#include "sensors/sampler.h"
#include "storage/boot_store.h"

namespace {
using namespace enviro;

constexpr char nodeId[] = "drybox-001";
constexpr char sensorId[] = "dht11";
constexpr char metadataTopic[] = "env/v1/nodes/drybox-001/metadata";
constexpr char statusTopic[] = "env/v1/nodes/drybox-001/status";
constexpr char telemetryTopic[] = "env/v1/nodes/drybox-001/telemetry";
constexpr char heartbeatTopic[] = "env/v1/nodes/drybox-001/heartbeat";
#ifdef ENVIRO_PLACEHOLDER_CONFIG
constexpr bool placeholderConfig = true;
#else
constexpr bool placeholderConfig = false;
#endif

char bootId[17]{};
Boot boot{nodeId, bootId, 0};
Outbox outbox;
Dht11 sensor(14);
Sampler sampler(sensor, outbox);

[[maybe_unused]] long portNumber(long value) { return value; }

[[maybe_unused]] long portNumber(const char* value) {
    char* end = nullptr;
    const long port = std::strtol(value, &end, 10);
    return *end == '\0' ? port : 0;
}

class DryboxLink final : public LinkIo {
public:
    bool configureWifi() {
        WiFi.persistent(false);
        const auto port = portNumber(ENVIRO_BROKER_PORT);
        if (placeholderConfig || isPlaceholder(ENVIRO_WIFI_SSID) || isPlaceholder(ENVIRO_WIFI_PASSWORD) ||
            isPlaceholder(ENVIRO_MQTT_PASSWORD) || std::strcmp(ENVIRO_MQTT_USERNAME, nodeId) != 0 ||
            !brokerAddress_.fromString(ENVIRO_BROKER_HOST) || brokerAddress_ == IPAddress(0, 0, 0, 0) ||
            port < 1 || port > 65535) {
            WiFi.mode(WIFI_OFF);
            return false;
        }
        brokerPort_ = static_cast<uint16_t>(port);
        WiFi.mode(WIFI_STA);
        WiFi.setAutoReconnect(false);
        return true;
    }

    bool begin(const char* bootReason) {
        bootReason_ = bootReason;
        if (!statusPayload(boot, false, "connection lost", payload_)) return false;
        mqtt_.begin(brokerAddress_, brokerPort_, statusTopic, payload_.c_str());
        return true;
    }

    uint64_t now() override { return board::uptimeMillis(); }
    uint32_t random() override { return board::random(); }
    bool wifiReady() override { return WiFi.status() == WL_CONNECTED; }
    void startWifi() override { WiFi.begin(ENVIRO_WIFI_SSID, ENVIRO_WIFI_PASSWORD); }
    void stopWifi() override { WiFi.disconnect(); }

    ConnectResult connectMqtt() override {
        if (!ntpStarted_) {
            startNtp(ENVIRO_NTP_SERVER);
            ntpStarted_ = true;
        }
        return mqtt_.connect(nodeId, ENVIRO_MQTT_USERNAME, ENVIRO_MQTT_PASSWORD);
    }

    bool pollMqtt() override { return mqtt_.poll(); }
    void abortMqtt() override { mqtt_.abort(); }

    bool publish(Message message, const Sample* sample) override {
        switch (message) {
            case Message::Metadata:
                return metadataPayload(boot, board::hardware(), "0.1.0", payload_) &&
                       mqtt_.publish(metadataTopic, payload_, true, 1);
            case Message::Online:
                if (!statusPayload(boot, true, bootReason_, payload_) ||
                    !mqtt_.publish(statusTopic, payload_, true, 1)) return false;
                bootReason_ = nullptr;
                return true;
            case Message::Telemetry:
                return publishSample(*sample);
            case Message::Heartbeat:
                return heartbeatPayload(boot, sampleTime(), now(), payload_) &&
                       mqtt_.publish(heartbeatTopic, payload_, false, 0);
        }
        return false;
    }

    void reportPlaceholder() override {
        Serial.println("Node configuration missing or invalid. Check secrets.h.");
    }

    void restart() override { board::restart(); }

private:
    bool publishSample(const Sample& sample) {
        const Readings readings{{{"temperature", "Cel", sample.temperature, sample.temperatureQuality},
                                 {"humidity", "%RH", sample.humidity, sample.humidityQuality}}};
        const Health health{wifiReady() ? static_cast<int>(WiFi.RSSI()) : 31, now(), board::freeHeap()};
        return telemetryPayload(boot, sample.sequence, {sample.synced, sample.epochSeconds}, sensorId,
                                readings.data(), readings.size(), health, payload_) &&
               mqtt_.publish(telemetryTopic, payload_, false, 1);
    }

    MqttConnection mqtt_;
    IPAddress brokerAddress_;
    uint16_t brokerPort_ = 0;
    std::string payload_;
    const char* bootReason_ = nullptr;
    bool ntpStarted_ = false;
};

DryboxLink linkIo;
std::optional<Link> runtimeLink;
bool configured = false;
}

void setup() {
    Serial.begin(115200);
    board::beginWatchdog();
    configured = linkIo.configureWifi();

    const auto high = board::random();
    const auto low = board::random();
    std::snprintf(bootId, sizeof bootId, "%08lx%08lx", static_cast<unsigned long>(high),
                  static_cast<unsigned long>(low));
    BootStore store;
    store.begin();
    const auto counter = advanceBootCounter(store, store.formatted());
    boot.counter = counter.counter;

    configured = configured && linkIo.begin(counter.reason);
    if (configured) sensor.begin();
    runtimeLink.emplace(linkIo, outbox, !configured);
}

void loop() {
    board::feedWatchdog();
    if (configured) sampler.tick(board::uptimeMillis(), sampleTime());
    runtimeLink->tick();
}
