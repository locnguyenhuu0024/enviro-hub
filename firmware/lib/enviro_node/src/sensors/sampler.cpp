#include "sampler.h"

namespace enviro {

void Sampler::tick(uint64_t now, const SampleTime& time) {
    const bool retrying = retryAt_ != 0;
    if (now < (retrying ? retryAt_ : nextSample_)) return;
    if (!retrying) nextSample_ = now + 60000;

    const auto readings = sensor_.read(firstReading_);
    const bool valid = readings[0].value && readings[1].value;
    if (!valid && !retrying) {
        retryAt_ = now + 2100;
        return;
    }

    retryAt_ = 0;
    if (valid) firstReading_ = false;
    outbox_.push({time.epochSeconds, sequence_++, static_cast<float>(readings[0].value.value_or(0)),
                  static_cast<float>(readings[1].value.value_or(0)), readings[0].quality,
                  readings[1].quality, time.synced});
}

}
