#pragma once

#include "ikv_store.h"

#if defined(ARDUINO_ARCH_ESP32)
#include <nvs.h>
#endif

namespace enviro {

class BootStore final : public IKvStore {
public:
    ~BootStore() override;
    bool begin();
    bool formatted() const { return formatted_; }
    ReadResult read(Slot slot, BootRecord& record) override;
    bool write(Slot slot, const BootRecord& record) override;

private:
    bool ready_ = false;
    bool formatted_ = false;
#if defined(ARDUINO_ARCH_ESP32)
    nvs_handle_t handle_{};
#endif
};

}
