#include "core.h"

#include <ArduinoJson.h>

#include <cmath>
#include <cstring>
#include <limits>

namespace enviro {
namespace {

constexpr size_t payloadLimit = 1024;

void identity(JsonDocument& json, const Boot& boot) {
    json["schema_version"] = 1;
    json["node_id"] = boot.nodeId;
    json["boot_id"] = boot.bootId;
}

bool setTime(JsonDocument& json, const SampleTime& time) {
    json["time_quality"] = time.synced ? "synced" : "unsynced";
    if (time.synced) {
        char utc[21];
        if (!formatUtc(time.epochSeconds, utc)) return false;
        json["timestamp"] = std::string(utc);
    }
    return true;
}

bool serialize(JsonDocument& json, std::string& payload) {
    if (json.overflowed()) return false;
    const size_t bytes = measureJson(json);
    if (bytes > payloadLimit) return false;
    payload.reserve(bytes);
    return serializeJson(json, payload) == bytes;
}

const char* qualityName(Quality quality) {
    switch (quality) {
        case Quality::Good: return "good";
        case Quality::Uncertain: return "uncertain";
        case Quality::OutOfRange: return "out_of_range";
        case Quality::SensorError: return "sensor_error";
    }
    return "sensor_error";
}

double roundReading(double value) {
    // A double this large already has no representable fractional part.
    return std::abs(value) > std::numeric_limits<double>::max() / 10
               ? value
               : std::round(value * 10) / 10;
}

}

bool telemetryPayload(const Boot& boot, uint32_t sequence, const SampleTime& time, const char* sensorId,
                      const Reading* readings, size_t count, const Health& health, std::string& payload) {
    payload.clear();
    if (count == 0 || count > 32) return false;

    JsonDocument json;
    identity(json, boot);
    json["boot_counter"] = boot.counter;
    json["sequence"] = sequence;
    if (!setTime(json, time)) return false;

    auto metrics = json["metrics"].to<JsonArray>();
    for (size_t i = 0; i < count; ++i) {
        const auto& reading = readings[i];
        for (size_t previous = 0; previous < i; ++previous) {
            if (std::strcmp(readings[previous].type, reading.type) == 0) return false;
        }
        auto metric = metrics.add<JsonObject>();
        metric["sensor_id"] = sensorId;
        metric["type"] = reading.type;
        if (reading.quality == Quality::SensorError || !reading.value || !std::isfinite(*reading.value)) {
            metric["value"] = nullptr;
            metric["unit"] = reading.unit;
            metric["quality"] = "sensor_error";
        } else {
            metric["value"] = roundReading(*reading.value);
            metric["unit"] = reading.unit;
            metric["quality"] = qualityName(reading.quality);
        }
    }

    auto healthJson = json["health"].to<JsonObject>();
    if (validRssi(health.rssi)) healthJson["rssi"] = health.rssi;
    healthJson["uptime_sec"] = uptimeSeconds(health.uptimeMillis);
    healthJson["free_heap"] = health.freeHeap;
    return serialize(json, payload);
}

bool heartbeatPayload(const Boot& boot, const SampleTime& time, uint64_t uptimeMillis, std::string& payload) {
    payload.clear();
    JsonDocument json;
    identity(json, boot);
    json["boot_counter"] = boot.counter;
    json["uptime_sec"] = uptimeSeconds(uptimeMillis);
    return setTime(json, time) && serialize(json, payload);
}

bool metadataPayload(const Boot& boot, const char* hardware, const char* firmwareVersion, std::string& payload) {
    payload.clear();
    JsonDocument json;
    identity(json, boot);
    json["boot_counter"] = boot.counter;
    json["hardware"] = hardware;
    json["firmware_version"] = firmwareVersion;
    json["capabilities"].to<JsonArray>().add("telemetry");
    json["sample_interval_sec"] = 60;
    auto sensor = json["sensors"].to<JsonArray>().add<JsonObject>();
    sensor["id"] = "dht11";
    sensor["driver"] = "dht11";
    auto metrics = sensor["metrics"].to<JsonArray>();
    metrics.add("temperature");
    metrics.add("humidity");
    return serialize(json, payload);
}

bool statusPayload(const Boot& boot, bool online, const char* reason, std::string& payload) {
    payload.clear();
    JsonDocument json;
    identity(json, boot);
    json["state"] = online ? "online" : "offline";
    if (reason != nullptr) json["reason"] = reason;
    return serialize(json, payload);
}

}
