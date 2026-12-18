# EnviroHub app

From this directory, run `flutter pub get`, then `flutter run -d chrome` or
`flutter run -d macos`. On first run, open Settings and enter the server URL
and API token. Test connection checks process health and then authenticates
against the system endpoint. Save applies the credentials to the app.

Use HTTPS for public servers. The web app defaults to the page origin. Its
token is scoped to the browser tab unless **Remember on this device** is
enabled. Native builds store credentials using the platform secure store.

The app follows the device language when it supports Vietnamese or English
and otherwise uses English. Update both ARB files for app copy, then run
`dart run tool/generate_messages.dart` and format the resulting Dart file.
The checked-in Dart catalog lets builds consume the ARB messages without
changing the Flutter scaffold's manifest settings.

Run `flutter analyze` and `flutter test` to verify changes. Build targets are
`flutter build web`, `flutter build macos --debug`,
`flutter build ios --simulator --no-codesign`, and `flutter build apk --debug`.

## Dashboard and local live test

Open a device from Overview to see its sensors and device health. Numeric
readings open History with 1-hour raw data and 24-hour or 7-day aggregates.
The connection banner offers Retry now when the live stream is unavailable.

On macOS with Flutter, Xcode and Docker running, run
`bash integration_test/run_local.sh` from this directory. The helper uses the
disposable Phase 1 Compose test project and simulator. It supplies the test
credential through the process environment and cleans up the simulator and
stack on exit. The test waits for a simulator device and an advancing reading
after the initial live snapshot.
