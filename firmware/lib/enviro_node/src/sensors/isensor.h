#pragma once

#include <array>
#include <cstdint>
#include <optional>

namespace enviro {

enum class Quality : uint8_t { Good, Uncertain, OutOfRange, SensorError };

struct Reading {
    const char* type;
    const char* unit;
    std::optional<double> value;
    Quality quality;
};

using Readings = std::array<Reading, 2>;

class ISensor {
public:
    virtual ~ISensor() = default;
    virtual Readings read(bool firstReading) = 0;
};

}
