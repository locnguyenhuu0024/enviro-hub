#pragma once

#include <DHT.h>
#include "isensor.h"

namespace enviro {

class Dht11 final : public ISensor {
public:
    explicit Dht11(uint8_t pin) : driver_(pin, DHT11) {}
    void begin() { driver_.begin(); }
    Readings read(bool firstReading) override;

private:
    DHT driver_;
};

}
