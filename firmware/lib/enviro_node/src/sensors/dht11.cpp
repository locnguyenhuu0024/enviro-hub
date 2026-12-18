#if defined(ARDUINO_ARCH_ESP8266) || defined(ARDUINO_ARCH_ESP32)
#include "dht11.h"
#include "../core/core.h"

namespace enviro {

Readings Dht11::read(bool firstReading) {
    const auto temperature = driver_.readTemperature();
    const auto humidity = driver_.readHumidity();  // Uses the same DHT transaction.
    return dhtReadings(temperature, humidity, true, firstReading);
}

}
#endif
