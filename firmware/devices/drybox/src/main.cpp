#include <Arduino.h>

#include "node_config.h"
#include "core/core.h"

void setup() {
    Serial.begin(115200);
}

void loop() {
#ifdef ENVIRO_PLACEHOLDER_CONFIG
    static unsigned long lastReport = millis() - 10000UL;
    const auto now = millis();
    if (now - lastReport >= 10000UL && enviro::isPlaceholder(ENVIRO_WIFI_SSID)) {
        Serial.println("Missing node credentials. Create secrets.h before connecting.");
        lastReport = now;
    }
#endif
    yield();
}
