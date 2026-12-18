#include "link.h"

namespace enviro {
namespace {
constexpr uint64_t wifiTimeout = 15000;
constexpr uint64_t heartbeatInterval = 60000;
constexpr uint64_t sessionTimeout = 60 * heartbeatInterval;
constexpr uint64_t placeholderInterval = 10000;
}

Link::Link(LinkIo& io, Outbox& outbox, bool placeholder)
    : io_(io), outbox_(outbox), placeholder_(placeholder) {}

void Link::retry() {
    io_.abortMqtt();
    if (session_) sessionEndedAt_ = io_.now();
    session_ = false;
    deadline_ = io_.now() + backoff_.next(io_.random());
    state_ = State::Waiting;
}

void Link::tick() {
    const auto now = io_.now();
    if (placeholder_) {
        if (now >= deadline_) {
            io_.reportPlaceholder();
            deadline_ = now + placeholderInterval;
        }
        return;
    }

    if (!session_ && now - sessionEndedAt_ >= sessionTimeout) {
        io_.restart();
        return;
    }

    if (session_ && (!io_.wifiReady() || !io_.pollMqtt())) {
        retry();
        return;
    }

    switch (state_) {
        case State::Waiting:
            if (now < deadline_) return;
            if (io_.wifiReady()) {
                state_ = State::Mqtt;
            } else {
                io_.startWifi();
                deadline_ = now + wifiTimeout;
                state_ = State::Wifi;
            }
            return;
        case State::Wifi:
            if (io_.wifiReady()) {
                state_ = State::Mqtt;
            } else if (now >= deadline_) {
                io_.stopWifi();
                retry();
            }
            return;
        case State::Mqtt:
            if (!io_.wifiReady()) {
                retry();
                return;
            }
            switch (io_.connectMqtt()) {
                case ConnectResult::Pending: break;
                case ConnectResult::Failed: retry(); break;
                case ConnectResult::Connected:
                    session_ = true;
                    state_ = State::Metadata;
                    break;
            }
            return;
        case State::Metadata:
            if (io_.publish(Message::Metadata)) state_ = State::Announce;
            else retry();
            return;
        case State::Announce:
            if (io_.publish(Message::Online)) {
                backoff_.reset();
                nextHeartbeat_ = io_.now() + heartbeatInterval;
                state_ = State::Online;
            } else {
                retry();
            }
            return;
        case State::Online:
            if (now >= nextHeartbeat_) {
                nextHeartbeat_ = now + heartbeatInterval;
                if (!io_.publish(Message::Heartbeat)) retry();
                return;
            }
            // One synchronous QoS1 operation per tick keeps the loop responsive.
            if (const auto* sample = outbox_.peek()) {
                if (io_.publish(Message::Telemetry, sample)) outbox_.ack(sample->sequence);
                else retry();
            }
            return;
    }
}

}
