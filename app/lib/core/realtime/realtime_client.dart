/// Lifecycle contract for the realtime transport implemented in Task 12.
abstract interface class RealtimeClient {
  Future<void> connect();
  Future<void> disconnect();
}
