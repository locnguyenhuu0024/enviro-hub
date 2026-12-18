#if defined(ARDUINO_ARCH_ESP8266) || defined(ARDUINO_ARCH_ESP32)
#include "mqtt_connection.h"

#if defined(ARDUINO_ARCH_ESP32)
#include <lwip/sockets.h>
#endif

namespace enviro {
namespace {
constexpr int timeoutMs = 3000;
}

size_t MqttConnection::Socket::write(const uint8_t* data, size_t length) {
    // Avoid transport write retries that could outlast the MQTT command deadline.
#if defined(ARDUINO_ARCH_ESP8266)
    if (static_cast<size_t>(availableForWrite()) < length) return 0;
    return WiFiClient::write(data, length);
#else
    const auto sent = send(fd(), data, length, MSG_DONTWAIT);
    return sent > 0 ? static_cast<size_t>(sent) : 0;
#endif
}

void MqttConnection::begin(IPAddress address, uint16_t port, const char* willTopic, const char* willPayload) {
    address_ = address;
    port_ = port;
    mqtt_.begin(socket_);
    mqtt_.setOptions(30, true, timeoutMs);
    mqtt_.setWill(willTopic, willPayload, true, 1);
}

ConnectResult MqttConnection::connect(const char* id, const char* username, const char* password) {
    if (!tcpReady_) {
#if defined(ARDUINO_ARCH_ESP8266)
        socket_.setTimeout(timeoutMs);
        tcpReady_ = socket_.connect(address_, port_) == 1;
#else
        tcpReady_ = socket_.connect(address_, port_, timeoutMs) == 1;
#endif
        if (!tcpReady_) return ConnectResult::Failed;
        socket_.setNoDelay(true);
        return ConnectResult::Pending;
    }
    // The socket is already open. The library returns after CONNACK or timeout.
    return mqtt_.connect(id, username, password, true) ? ConnectResult::Connected : ConnectResult::Failed;
}

void MqttConnection::abort() {
    // Closing the socket without MQTT DISCONNECT allows the broker to send the will.
    socket_.stop();
    tcpReady_ = false;
}

bool MqttConnection::publish(const char* topic, const std::string& payload, bool retained, int qos) {
    // For QoS1 the library waits for PUBACK before returning true.
    return mqtt_.publish(topic, payload.data(), static_cast<int>(payload.size()), retained, qos);
}

}
#endif
