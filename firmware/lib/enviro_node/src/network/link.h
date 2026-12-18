#pragma once

#include "../core/core.h"

namespace enviro {

enum class Message { Metadata, Online, Telemetry, Heartbeat };
enum class ConnectResult { Pending, Connected, Failed };

class LinkIo {
public:
    virtual ~LinkIo() = default;
    virtual uint64_t now() = 0;
    virtual uint32_t random() = 0;
    virtual bool wifiReady() = 0;
    virtual void startWifi() = 0;
    virtual void stopWifi() = 0;
    virtual ConnectResult connectMqtt() = 0;
    virtual bool pollMqtt() = 0;
    virtual void abortMqtt() = 0;
    // For QoS1 messages, true means the broker acknowledged the publish.
    virtual bool publish(Message message, const Sample* sample = nullptr) = 0;
    virtual void reportPlaceholder() = 0;
    virtual void restart() = 0;
};

class Link {
public:
    Link(LinkIo& io, Outbox& outbox, bool placeholder);
    void tick();

private:
    enum class State { Waiting, Wifi, Mqtt, Metadata, Announce, Online };
    void retry();

    LinkIo& io_;
    Outbox& outbox_;
    const bool placeholder_;
    State state_ = State::Waiting;
    Backoff backoff_;
    uint64_t deadline_ = 0;
    uint64_t sessionEndedAt_ = 0;
    uint64_t nextHeartbeat_ = 0;
    bool session_ = false;
};

}
