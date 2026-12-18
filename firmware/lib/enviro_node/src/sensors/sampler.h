#pragma once

#include "../core/core.h"

namespace enviro {

class Sampler {
public:
    Sampler(ISensor& sensor, Outbox& outbox) : sensor_(sensor), outbox_(outbox) {}
    void tick(uint64_t now, const SampleTime& time);

private:
    ISensor& sensor_;
    Outbox& outbox_;
    uint64_t nextSample_ = 0;
    uint64_t retryAt_ = 0;
    uint32_t sequence_ = 0;
    bool firstReading_ = true;
};

}
