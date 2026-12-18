#if defined(ARDUINO_ARCH_ESP8266) || defined(ARDUINO_ARCH_ESP32)
#include "boot_store.h"

#if defined(ARDUINO_ARCH_ESP8266)
#include <LittleFS.h>
#endif

namespace enviro {
namespace {
const char* key(Slot slot) {
#if defined(ARDUINO_ARCH_ESP8266)
    return slot == Slot::A ? "/boot_a" : "/boot_b";
#else
    return slot == Slot::A ? "boot_a" : "boot_b";
#endif
}
}

bool BootStore::begin() {
#if defined(ARDUINO_ARCH_ESP8266)
    LittleFS.setConfig(LittleFSConfig(false));
    ready_ = LittleFS.begin();
    if (!ready_) {
        formatted_ = LittleFS.format();
        ready_ = formatted_ && LittleFS.begin();
    }
#else
    ready_ = nvs_open("enviro", NVS_READWRITE, &handle_) == ESP_OK;
#endif
    return ready_;
}

BootStore::~BootStore() {
    if (!ready_) return;
#if defined(ARDUINO_ARCH_ESP8266)
    LittleFS.end();
#else
    nvs_close(handle_);
#endif
}

ReadResult BootStore::read(Slot slot, BootRecord& record) {
    if (!ready_) return ReadResult::Invalid;
#if defined(ARDUINO_ARCH_ESP8266)
    auto file = LittleFS.open(key(slot), "r");
    if (!file) return LittleFS.exists(key(slot)) ? ReadResult::Invalid : ReadResult::Absent;
    const bool complete = file.size() == record.size() &&
                          file.read(record.data(), record.size()) == static_cast<int>(record.size());
#else
    size_t length = record.size();
    const auto result = nvs_get_blob(handle_, key(slot), record.data(), &length);
    if (result == ESP_ERR_NVS_NOT_FOUND) return ReadResult::Absent;
    const bool complete = result == ESP_OK && length == record.size();
#endif
    return complete ? ReadResult::Present : ReadResult::Invalid;
}

bool BootStore::write(Slot slot, const BootRecord& record) {
    if (!ready_) return false;
#if defined(ARDUINO_ARCH_ESP8266)
    auto file = LittleFS.open(key(slot), "w");
    if (!file) return false;
    const auto written = file.write(record.data(), record.size());
    file.close();
    return written == record.size();
#else
    return nvs_set_blob(handle_, key(slot), record.data(), record.size()) == ESP_OK && nvs_commit(handle_) == ESP_OK;
#endif
}

}
#endif
