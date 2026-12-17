#pragma once

#include <array>
#include <cstdint>

namespace enviro {

enum class Slot { A, B };
enum class ReadResult { Absent, Invalid, Present };
using BootRecord = std::array<uint8_t, 16>;

class IKvStore {
public:
    virtual ~IKvStore() = default;

    // Return Invalid for an existing record that cannot be read in full.
    virtual ReadResult read(Slot slot, BootRecord& record) = 0;
    virtual bool write(Slot slot, const BootRecord& record) = 0;
};

}
