#pragma once

#if defined(ARDUINO_ARCH_ESP8266)
#include <ESP8266WiFi.h>
#else
#include <WiFi.h>
#endif
#include <MQTT.h>

#include "link.h"

namespace enviro {

class MqttConnection {
public:
    void begin(IPAddress address, uint16_t port, const char* willTopic, const char* willPayload);
    ConnectResult connect(const char* id, const char* username, const char* password);
    bool poll() { return mqtt_.loop(); }
    void abort();
    bool publish(const char* topic, const std::string& payload, bool retained, int qos);

private:
    class Socket final : public WiFiClient {
    public:
        using WiFiClient::write;
        size_t write(const uint8_t* data, size_t length) override;
    } socket_;

    MQTTClient mqtt_{128, 1024};
    IPAddress address_;
    uint16_t port_ = 0;
    bool tcpReady_ = false;
};

}
