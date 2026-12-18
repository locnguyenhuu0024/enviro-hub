#if defined(ARDUINO_ARCH_ESP8266) || defined(ARDUINO_ARCH_ESP32)
#include "ntp_clock.h"

#include <Arduino.h>
#include <atomic>
#include <ctime>
#if defined(ARDUINO_ARCH_ESP8266)
#include <coredecls.h>
#else
#include <esp_sntp.h>
#endif

namespace enviro {
namespace {
std::atomic<bool> synced{false};
}

void startNtp(const char* server) {
#if defined(ARDUINO_ARCH_ESP8266)
    settimeofday_cb([](bool fromSntp) {
        if (fromSntp) synced.store(true);
    });
#else
    sntp_set_time_sync_notification_cb([](struct timeval*) { synced.store(true); });
#endif
    configTime(0, 0, isPlaceholder(server) ? "pool.ntp.org" : server);
}

SampleTime sampleTime() {
    if (!synced.load()) return {false, 0};
    return {true, static_cast<int64_t>(std::time(nullptr))};
}

}
#endif
