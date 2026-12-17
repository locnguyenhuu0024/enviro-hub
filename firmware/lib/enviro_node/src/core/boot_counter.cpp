#include "core.h"

#include <algorithm>
#include <optional>

namespace enviro {
namespace {

// Four little-endian uint32 fields. CRC-32/ISO-HDLC covers the first three.
constexpr uint32_t magic = 0x52564e45;  // "ENVR"
constexpr uint32_t version = 1;
constexpr unsigned crcOffset = 12;

void putUint32(BootRecord& record, unsigned offset, uint32_t value) {
    for (unsigned i = 0; i < 4; ++i) {
        record[offset + i] = static_cast<uint8_t>(value >> (8 * i));
    }
}

uint32_t getUint32(const BootRecord& record, unsigned offset) {
    uint32_t value = 0;
    for (unsigned i = 0; i < 4; ++i) {
        value |= static_cast<uint32_t>(record[offset + i]) << (8 * i);
    }
    return value;
}

uint32_t checksum(const BootRecord& record) {
    uint32_t crc = UINT32_MAX;
    for (unsigned byte = 0; byte < crcOffset; ++byte) {
        crc ^= record[byte];
        for (unsigned bit = 0; bit < 8; ++bit) {
            crc = (crc >> 1) ^ ((crc & 1U) ? 0xedb88320U : 0);
        }
    }
    return ~crc;
}

struct StoredCounter {
    bool exists;
    std::optional<uint32_t> value;
};

StoredCounter readCounter(IKvStore& store, Slot slot) {
    BootRecord record{};
    const auto result = store.read(slot, record);
    if (result == ReadResult::Present && getUint32(record, 0) == magic &&
        getUint32(record, 4) == version && getUint32(record, crcOffset) == checksum(record)) {
        return {true, getUint32(record, 8)};
    }
    return {result != ReadResult::Absent, std::nullopt};
}

bool writeVerified(IKvStore& store, Slot slot, const BootRecord& record) {
    for (unsigned attempt = 0; attempt < 4; ++attempt) {  // Initial write and three retries.
        const bool written = store.write(slot, record);
        BootRecord readback{};
        const auto result = store.read(slot, readback);
        if (written && result == ReadResult::Present && readback == record) return true;
    }
    return false;
}

uint32_t saturatingAdd(uint32_t value, uint32_t increment) {
    return UINT32_MAX - value < increment ? UINT32_MAX : value + increment;
}

}

BootRecord encodeBootRecord(uint32_t counter) {
    BootRecord record{};
    putUint32(record, 0, magic);
    putUint32(record, 4, version);
    putUint32(record, 8, counter);
    putUint32(record, crcOffset, checksum(record));
    return record;
}

BootAdvance advanceBootCounter(IKvStore& store, bool formatted) {
    const auto a = readCounter(store, Slot::A);
    const auto b = readCounter(store, Slot::B);
    const uint32_t maxKnown = std::max(a.value.value_or(0), b.value.value_or(0));
    uint32_t next = 1;
    Slot target = Slot::A;
    bool writeBoth = false;
    const char* reason = nullptr;

    const bool reset = formatted || (!a.value && !b.value && (a.exists || b.exists));
    if (reset) {
        writeBoth = true;
        reason = "boot_counter_reset";
    } else if (a.value && b.value) {
        next = saturatingAdd(maxKnown, 1);
        target = *a.value <= *b.value ? Slot::A : Slot::B;
    } else if (a.value || b.value) {
        target = a.value ? Slot::B : Slot::A;
        writeBoth = a.value ? b.exists : a.exists;
        next = saturatingAdd(maxKnown, writeBoth ? 2 : 1);
    }

    const auto record = encodeBootRecord(next);
    const bool firstVerified = writeVerified(store, target, record);
    // During repair, preserve the only valid record until its peer is verified.
    const bool shouldWriteSecond = writeBoth && (reset || firstVerified);
    const bool secondVerified = !shouldWriteSecond ||
                                writeVerified(store, target == Slot::A ? Slot::B : Slot::A, record);
    if (!firstVerified || !secondVerified) {
        return {saturatingAdd(maxKnown, 2), "boot_counter_unpersisted"};
    }
    return {next, reason};
}

}
