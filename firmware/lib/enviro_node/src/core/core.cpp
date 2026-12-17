#include "core.h"

#include <cmath>
#include <cstdio>
#include <cstring>

namespace enviro {

Readings dhtReadings(double temperature, double humidity, bool readSucceeded, bool firstReading) {
    const bool invalid = !readSucceeded || !std::isfinite(temperature) || !std::isfinite(humidity) ||
                         humidity < 0 || humidity > 100 || (temperature == 0 && humidity == 0);
    if (invalid) {
        return {{{"temperature", "Cel", std::nullopt, Quality::SensorError},
                 {"humidity", "%RH", std::nullopt, Quality::SensorError}}};
    }

    const auto quality = [firstReading](bool inRange) {
        if (firstReading) return Quality::Uncertain;
        return inRange ? Quality::Good : Quality::OutOfRange;
    };
    return {{{"temperature", "Cel", temperature, quality(temperature >= 0 && temperature <= 50)},
             {"humidity", "%RH", humidity, quality(humidity >= 20 && humidity <= 90)}}};
}

uint32_t backoffCap(uint32_t attempt) {
    return attempt >= 6 ? 60000 : (1000U << attempt);
}

uint32_t Backoff::next(uint32_t random) {
    const uint32_t cap = backoffCap(attempt_);
    if (cap < 60000) ++attempt_;
    return static_cast<uint32_t>((static_cast<uint64_t>(random) * (cap + 1)) >> 32);
}

void Outbox::push(const Sample& sample) {
    const size_t tail = (head_ + size_) % capacity;
    samples_[tail] = sample;
    if (size_ == capacity) {
        head_ = (head_ + 1) % capacity;
        if (dropped_ < UINT32_MAX) ++dropped_;
    } else {
        ++size_;
    }
}

const Sample* Outbox::peek() const {
    return size_ == 0 ? nullptr : &samples_[head_];
}

bool Outbox::ack(uint32_t sequence) {
    if (size_ == 0 || samples_[head_].sequence != sequence) return false;
    head_ = (head_ + 1) % capacity;
    --size_;
    return true;
}

uint32_t uptimeSeconds(uint64_t uptimeMillis) {
    const uint64_t seconds = uptimeMillis / 1000;
    return seconds > UINT32_MAX ? UINT32_MAX : static_cast<uint32_t>(seconds);
}

bool validRssi(int rssi) {
    return rssi >= -127 && rssi <= 0;
}

bool isPlaceholder(const char* value) {
    return value == nullptr || *value == '\0' || std::strcmp(value, "<SET_BY_USER>") == 0;
}

bool formatUtc(int64_t epochSeconds, char (&utc)[21]) {
    // Bound the date before converting on targets with 32-bit time_t.
    constexpr int64_t firstSecond = -62135596800LL;  // 0001-01-01
    constexpr int64_t lastSecond = 253402300799LL;   // 9999-12-31
    if (epochSeconds < firstSecond || epochSeconds > lastSecond) return false;

    constexpr int secondsPerDay = 86400;
    constexpr int daysPerCycle = 146097;  // Gregorian 400-year cycle.
    const int64_t elapsed = epochSeconds - firstSecond;
    const int days = static_cast<int>(elapsed / secondsPerDay);
    const int seconds = static_cast<int>(elapsed % secondsPerDay);
    int year = 1 + 400 * (days / daysPerCycle);
    int dayOfYear = days % daysPerCycle;
    const auto leap = [](int y) { return y % 4 == 0 && (y % 100 != 0 || y % 400 == 0); };
    while (dayOfYear >= 365 + leap(year)) {
        dayOfYear -= 365 + leap(year);
        ++year;
    }

    constexpr int monthLengths[] = {31, 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31};
    int month = 0;
    while (true) {
        const int daysInMonth = monthLengths[month] + (month == 1 && leap(year));
        if (dayOfYear < daysInMonth) break;
        dayOfYear -= daysInMonth;
        ++month;
    }
    return std::snprintf(utc, sizeof utc, "%04d-%02d-%02dT%02d:%02d:%02dZ", year, month + 1,
                         dayOfYear + 1, seconds / 3600, (seconds / 60) % 60, seconds % 60) == 20;
}

}
