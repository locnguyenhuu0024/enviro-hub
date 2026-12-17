#pragma once

#include <array>
#include <cstddef>
#include <cstdint>
#include <string>

#include "../sensors/isensor.h"
#include "../storage/ikv_store.h"

namespace enviro {

struct Boot {
    const char* nodeId;
    const char* bootId;
    uint32_t counter;
};

struct Health {
    int rssi;
    uint64_t uptimeMillis;
    uint32_t freeHeap;
};

struct SampleTime {
    bool synced;
    int64_t epochSeconds;
};

struct Sample {
    int64_t epochSeconds;
    uint32_t sequence;
    float temperature;
    float humidity;
    Quality temperatureQuality;
    Quality humidityQuality;
    bool synced;
};

class Outbox {
public:
    static constexpr size_t capacity = 360;
    void push(const Sample& sample);
    const Sample* peek() const;
    bool ack(uint32_t sequence);
    size_t size() const { return size_; }
    uint32_t dropped() const { return dropped_; }

private:
    std::array<Sample, capacity> samples_{};
    size_t head_ = 0;
    size_t size_ = 0;
    uint32_t dropped_ = 0;
};

class Backoff {
public:
    // Supply a uniform 32-bit draw. Returns a delay in [0, cap] milliseconds.
    uint32_t next(uint32_t random);
    void reset() { attempt_ = 0; }

private:
    uint32_t attempt_ = 0;
};

struct BootAdvance {
    uint32_t counter;
    const char* reason;
};

uint32_t backoffCap(uint32_t attempt);
BootRecord encodeBootRecord(uint32_t counter);
BootAdvance advanceBootCounter(IKvStore& store, bool formatted = false);
Readings dhtReadings(double temperature, double humidity, bool readSucceeded, bool firstReading);
uint32_t uptimeSeconds(uint64_t uptimeMillis);
bool validRssi(int rssi);
bool isPlaceholder(const char* value);
bool formatUtc(int64_t epochSeconds, char (&utc)[21]);

bool telemetryPayload(const Boot& boot, uint32_t sequence, const SampleTime& time, const char* sensorId,
                      const Reading* readings, size_t count, const Health& health, std::string& payload);
bool heartbeatPayload(const Boot& boot, const SampleTime& time, uint64_t uptimeMillis, std::string& payload);
bool metadataPayload(const Boot& boot, const char* hardware, const char* firmwareVersion, std::string& payload);
bool statusPayload(const Boot& boot, bool online, const char* reason, std::string& payload);

}
