# Wapi · local messaging pilot

A Flutter client patch and a Go business API for an independent Matrix network.
Early development only. Local data is stored without encryption. No deployment, no WhatsApp access and no real customer data.
Use a disposable test server and two test accounts. No GitHub Actions required.

## Quick browser test on one PC

Install Go 1.24 or newer. From a checkout of main on Windows run:

~~~powershell
.\test-web.cmd
~~~

On Linux or macOS run **go run ./cmd/wapi web**. Visit http://127.0.0.1:8080 in one regular window and one private window. Use this exact address. No Flutter installation, cloud accounts or Matrix server required for this mode.

1. Create a fictional business in one window and a customer with a different name in the other. Use disposable passwords. All test accounts are listed in the contact picker.
2. Select the other user in each window. Test text, Hindi, JPEG, PNG, PDF, MP4 and WebM video files up to 8 MiB. Image previews load inline and video preview loads when selected. Filenames are saved with new messages. File downloads are unscanned. The shared workspace has a 64 MiB file budget.
3. Choose Voice or Video, allow browser access and answer in the other window. Use headphones. WebRTC uses direct connections only. Without a working peer route it cannot carry media. This pilot has no TURN, offline calls or push.
4. In the business window, open API for temporary IDs and the token. Open Test incoming webhook to enable and inspect a signed event delivered to an internal loopback receiver. The customer ID is below their chat name. The local sandbox implements number lookup, subscription challenge and text sends. Rotate invalidates the previous token. Never use Meta or live CRM tokens.
5. Exit signs out. Ctrl+C stops the server. Accounts, messages and attachments remain in local/web.db. Sessions and test API tokens reset on restart.

This small embedded HTML and JavaScript client uses a local Go server and a bbolt database. Set WAPI_EPHEMERAL=1 before starting for temporary in-memory testing. It does **not** connect to the Flutter app, Matrix, WhatsApp or a live WACRM. Messages are readable by the test server. Do not expose it via a tunnel. One active browser per account. Use the Matrix gateway below for external integration tests. The two modes are independent.

Browser regression test with Python Playwright and Chromium installed: start a fresh empty web workspace and run python tests/browser.py. Set CHROMIUM to a custom Chromium executable if necessary. SIGNAL_ONLY=1 tests offer/answer and hang-up without asserting media transport.

## Business inbox tools

Business accounts can pin a conversation, save private customer notes, and set a follow-up date in the conversation options menu. The Due filter shows follow-ups whose time has passed, excluding conversations marked Done. Dates are displayed in the browser's local timezone. These are local pilot features, not shared team notes or notifications. All local data remains unencrypted and is for fictional testing only.

## Browser controls

The local pilot includes a navigation rail, local dark-mode preference, emoji picker, drag-and-drop file upload and replies to messages in the same conversation. Chats show sent and read states. Calls show elapsed time after a connection. Calls and Contacts have local screens with redial and missed call history. Business accounts have a customer profile panel with private notes, follow-up time, shared files and recent calls. Call history stores signalling events, not guaranteed network delivery or verified call duration. Call audio and video still require end-to-end device testing. Voice notes can be recorded and played in supported browsers using microphone permission. The live waveform shows input while recording. A note is limited to 60 seconds and 2 MiB. Voice notes are available within the local pilot only and are not sent via the WACRM test bridge.

## Windows PC

Install Git, Go 1.24 or newer and Flutter 3.44 or newer with Dart 3.12 or newer.
For Android, install the Android SDK and connect a test phone.

~~~powershell
git clone https://github.com/Virencq/Wapi.git
Set-Location Wapi
go test -v ./...
go vet ./...
go build -trimpath -ldflags="-s -w" -o wapi.exe ./cmd/wapi
flutter doctor -v
flutter devices
Set-Location ui
flutter pub get
flutter test
Set-Location ..
~~~

The UI tests run independently of the upstream messenger. For a first Android build:

~~~powershell
go run ./cmd/setup
Set-Location client
flutter pub get
flutter gen-l10n
flutter build apk --debug
~~~

Setup fetches [FluffyChat at a pinned revision](https://github.com/krille-chan/fluffychat/tree/def662ee5b95ce12e98deb19b29f339d474c94b9),
applies client.patch and copies the tested business tile into the generated client.
It refuses to overwrite an existing client directory. Keep changes in the patch and ui folder.
The Flutter client modifications follow upstream AGPL-3.0-or-later. Retain notices and provide the corresponding source for modified distributions. No store signing or production branding is configured.

Use a test Matrix homeserver reachable from the device over HTTPS. Replace both example values with the actual server name and the approved business room ID. Never put tokens in build flags.

~~~powershell
flutter run --dart-define=WAPI_HOME=chat.example.org '--dart-define=WAPI_ROOM=!example:chat.example.org'
~~~

Android includes an optional Phone contacts menu on the New chat screen. It opens the Android contact creator or lets the user select and edit an existing phone contact using the system editor. This does not import contacts, discover Wapi users or synchronize the phone address book. Verify on a physical Android device.

The contact integration uses the MIT-licensed [flutter_contacts](https://github.com/QuisApp/flutter_contacts) plugin at commit `33bcec6c65cce100fd8172d17ee1b1acc39b2164`. Flutter resolves it from GitHub during setup. It requires Flutter 3.44+ and Dart 3.12+. Generated `client/pubspec.lock` is updated by `flutter pub get`; re-run the dependency installation once after applying changes.

Google Drive chat backup is not implemented. Google's [Drive appDataFolder](https://developers.google.com/workspace/drive/api/guides/appdata), [googleapis.dart](https://github.com/google/googleapis.dart) (BSD-3-Clause) and [google_sign_in](https://github.com/flutter/packages/tree/main/packages/google_sign_in/google_sign_in) (BSD-3-Clause) are candidates. A restorable chat archive and audited encryption/key recovery need to be implemented before offering backup.

The tile appears for joined members only. Without WAPI_ROOM there is no shortcut. A phone's localhost is the phone itself.
The base client includes Linux and macOS targets. For web, review upstream scripts/prepare-web.sh and prepare the web dependencies before building. These platforms and Android still need device/build verification.

## Live, isolated text test

On Linux with Python 3.12, Go and ports 8008 and 8787 free:

~~~sh
python3 -m venv local/venv
. local/venv/bin/activate
python -m pip install matrix-synapse==1.167.1
python tests/live.py
~~~

The script starts a temporary [Synapse](https://github.com/element-hq/synapse) server,
creates a business account and customer, checks discovery and subscription, sends text
through Wapi, verifies retrieval by the customer, and checks a signed Hindi reply
against a local test receiver. It then enables room encryption and checks rejection.
It tears down the test data on exit. Synapse is a separate test dependency, not a Go homeserver.
No WACRM account or Meta credential is used.

## Run the gateway against your own test server

1. Create an invite-only, unencrypted business test room with exactly two joined users.
   Explain that staff and software can read this room and get consent first.
   Never disable encryption on a personal chat. Do not reuse a personal login.
2. Run ./wapi.exe init from the project root to create local/config.json. It generates distinct credentials once and refuses to overwrite existing settings. Restrict file access to your OS user.
   Use the dedicated bot access token for MatrixToken. Set distinct random Token, VerifyToken
   and AppSecret values (at least 32 random bytes each, encoded as hex). Use only synthetic
   digits for the customer lookup key. The mapping is manual and does not verify a phone.
3. Configure the test callback you control. GET must verify hub.verify_token and
   return hub.challenge unchanged. Exclude the query from access logs. POST must verify
   X-Hub-Signature-256 against HMAC-SHA256 of the raw body with AppSecret and deduplicate
   message IDs before acknowledging. Use TLS outside loopback.
4. Run go run ./cmd/wapi check to test the bot identity, room policies and webhook challenge. Then run go run ./cmd/wapi. It listens on 127.0.0.1:8787 only.
   Send a subscription request on each restart and wait for Subscription ready on first setup.
   On subsequent runs the cursor resumes after subscription. Never reuse cursor files for a different account.

## API subset

Base http://127.0.0.1:8787/v21.0 with Authorization: Bearer followed by the Wapi Token.
GET /health is outside the version prefix. All credentials must be separate from Meta.

| Route | Implemented behavior |
|---|---|
| GET /{phone_id} | Test identity |
| GET /{business_id}/phone_numbers | Number discovery |
| POST /{business_id}/subscribed_apps | Verify callback challenge and activate |
| GET /{business_id}/subscribed_apps | In-process subscription state |
| POST /{phone_id}/messages | Send text or an uploaded attachment to an approved Matrix room |
| POST /{phone_id}/media | Upload JPEG, PNG or PDF using multipart fields file and messaging_product=whatsapp |

~~~json
{"messaging_product":"whatsapp","to":"15550100001","type":"text","text":{"body":"Order received"}}
~~~

The compatibility field is a wire format only. No message goes to WhatsApp. Use a unique
Idempotency-Key per logical send and reuse it only for retries of that same payload.
Inbound sync begins at activation. Callback failures retry the batch and may replay events.
A limited sync stops progress until manually reconciled. Current membership checks
are not atomic with sends. Do not rely on them as a production security boundary.

## Still open

No provider selector in WACRM yet. Switching requires provider-specific URLs, tokens,
webhook verification, ID routing and connection checks there. No PIN registration, templates,
inbound media, read/delivery events, app-level onboarding, multi-tenant isolation, key rotation,
production call service, push setup or release builds yet. No production security audit.

## Browser client (build path, unverified)

Run the Windows setup above through client preparation. Review client/scripts/prepare-web.sh first. It downloads third-party artifacts and the LiveKit client source. Use a clean generated checkout without personal files. On Windows use Git Bash with Flutter, Go, curl, unzip, sed and Mike Farah yq on PATH. From the Wapi root:

~~~bash
export WAPI_HOME=chat.example.org
export WAPI_ROOM='!example:chat.example.org'
bash build-web.sh
python -m http.server 8080 --bind 127.0.0.1 --directory client/build/web
~~~

Open http://127.0.0.1:8080 on the PC. Replace the placeholders first. The browser uses Matrix credentials. Never embed the business API key, Matrix bot token or webhook secret in the web bundle. The optional business shortcut is only for a joined test room. No separate web admin panel is included.

## Outbound attachment pilot

Upload to the media endpoint with the bearer token. Use the returned id in a message:

~~~json
{"messaging_product":"whatsapp","to":"15550100001","type":"document","document":{"id":"REPLACE","filename":"quote.pdf","caption":"Test quote"}}
~~~

For PNG or JPEG use image for both type and payload key. Limit 8 MiB. IDs expire after one hour or a restart. Expiry does not delete the file from Matrix. The gateway checks file signatures only. No antivirus scanning or remote link fetching. Use synthetic files only.

## Performance checks for releases

The Windows build command strips debug symbols. Omit the linker flags for debugging.
The gateway reads only a 512-byte header to identify attachments and reuses multipart data for upload.
For signed Android builds use flutter build apk --release --split-per-abi after signing configuration.
Compare the APK for one CPU architecture, not the combined debug APK.
Measure a cold launch to the first usable chat list and message latency on the same phone across builds.
For web, measure transferred bytes and time to first usable chat on a cold browser cache, then repeat with a warm cache.


## WACRM compatibility work in progress

The Wapi web pilot includes an opt-in **local test bridge for incoming text**. It is disabled by default. Set all three environment variables before starting Wapi web:

- WAPI_BRIDGE_BUSINESS — the Wapi business account ID shown in Wapi.
- WAPI_BRIDGE_URL — an HTTP callback on literal 127.0.0.1 with an explicit port, using a test receiver.
- WAPI_BRIDGE_SECRET — a dedicated random signing secret, at least 32 characters. Never use a real Meta app secret or access token for a pilot.

Messages received by that Wapi business account after startup are saved in a local outbox along with the message. Wapi sends a Meta-shaped text event with an X-Hub-Signature-256 HMAC. Failed or ambiguous deliveries are retried in order, including after restart. Receivers must verify the raw body and deduplicate event IDs. HTTP success acknowledges the event. The outbox contains unencrypted test data. Use fictional messages only.

Keep the same business ID, URL and secret across restarts until the outbox is delivered. A changed business ID blocks delivery of old queued events. Disabling the bridge leaves the outbox untouched. Changing callbacks or secrets changes where pending events are delivered. Stop Wapi before backing up its local database. No queued events are exported retroactively. Attachments and delivery/read status callbacks are not bridged. The built-in webhook inspection remains independent.

This is a Wapi-side foundation, not a connected WACRM installation. WACRM currently targets Meta and requires a provider-specific API base URL, separate credentials and inbound verification before testing. Do not point this pilot at a live CRM or expose it to the internet.
