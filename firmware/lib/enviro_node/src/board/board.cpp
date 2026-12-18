#include "board.h"

#if defined(ARDUINO_ARCH_ESP8266) || defined(ARDUINO_ARCH_ESP32)
#include <Arduino.h>
#if defined(ARDUINO_ARCH_ESP32)
#include <esp_system.h>
#include <esp_task_wdt.h>
#include <esp_timer.h>
#endif

namespace enviro::board {

void beginWatchdog() {
#if defined(ARDUINO_ARCH_ESP32)
    enableLoopWDT();
#endif
}

void feedWatchdog() {
#if defined(ARDUINO_ARCH_ESP8266)
    ESP.wdtFeed();
#else
    if (esp_task_wdt_status(nullptr) == ESP_OK) esp_task_wdt_reset();
#endif
    yield();
}

uint64_t uptimeMillis() {
#if defined(ARDUINO_ARCH_ESP8266)
    return micros64() / 1000;
#else
    return esp_timer_get_time() / 1000;
#endif
}

uint32_t random() {
#if defined(ARDUINO_ARCH_ESP8266)
    return ESP.random();
#else
    return esp_random();
#endif
}

uint32_t freeHeap() { return ESP.getFreeHeap(); }
void restart() { ESP.restart(); }

const char* hardware() {
#if defined(ARDUINO_ARCH_ESP8266)
    return "nodemcuv2";
#else
    return "esp32dev";
#endif
}

}
#endif
