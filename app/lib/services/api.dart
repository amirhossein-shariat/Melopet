import 'package:flutter/foundation.dart' show kDebugMode;
import 'package:http/http.dart' as http;
import 'package:pocketbase/pocketbase.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'demo/demo_server.dart';

/// Backend address, baked in at build time:
///   flutter build apk --release --dart-define=API_URL=https://api.melopet.ir
/// (the default only reaches a server on the developer's own computer from the Android emulator).
const kDefaultApiUrl = String.fromEnvironment('API_URL', defaultValue: 'http://10.0.2.2:8090');

/// Build the web demo (in-app fake backend, no server needed):
///   flutter build web --dart-define=DEMO=true
/// A release build made without this flag cannot reach the demo backend at all.
const kDemoBuild = bool.fromEnvironment('DEMO');

const kAuthKey = 'pb_auth';
const kServerKey = 'server_url';
const kDemoKey = 'demo_mode';
const kAuthModeKey = 'auth_mode';

/// Why an SMS code is requested.
enum SmsPurpose { signup, reset }

/// Single access point to the PocketBase backend.
class Api {
  Api._();
  static late PocketBase pb;
  static late SharedPreferences prefs;

  static bool _demo = false;

  /// True while the app talks to the built-in fake backend instead of a real server.
  /// Only demo builds and developer (debug) builds can ever do that.
  static bool get isDemo => (kDemoBuild || kDebugMode) && _demo;

  static Future<void> init() async {
    prefs = await SharedPreferences.getInstance();
    _demo = prefs.getBool(kDemoKey) ?? kDemoBuild;
    // never reuse a sign-in made against the other kind of backend
    final mode = isDemo ? 'demo' : 'real';
    if (prefs.getString(kAuthModeKey) != mode) {
      await prefs.remove(kAuthKey);
      await prefs.setString(kAuthModeKey, mode);
    }
    pb = create(prefs);
  }

  static Future<void> setDemo(bool on) async {
    _demo = on;
    await prefs.setBool(kDemoKey, on);
    await prefs.setString(kAuthModeKey, on ? 'demo' : 'real');
    await prefs.remove(kAuthKey);
    pb.authStore.clear();
    pb = create(prefs);
  }

  /// Builds a client from stored prefs (also used by the background worker).
  static PocketBase create(SharedPreferences prefs) {
    final store = AsyncAuthStore(
      save: (data) async => prefs.setString(kAuthKey, data),
      initial: prefs.getString(kAuthKey),
      clear: () async => prefs.remove(kAuthKey),
    );
    if (isDemo) {
      return PocketBase(DemoServer.base, authStore: store, lang: 'fa', httpClientFactory: DemoClient.new);
    }
    return PocketBase(serverUrl(prefs), authStore: store, lang: 'fa');
  }

  static String serverUrl(SharedPreferences prefs) {
    // a release build talks only to the address it was built with
    final v = kDebugMode ? prefs.getString(kServerKey) : null;
    return (v == null || v.trim().isEmpty) ? kDefaultApiUrl : v.trim();
  }

  static Future<void> setServer(String url) async {
    await prefs.setString(kServerKey, url.trim());
    pb.authStore.clear();
    pb = create(prefs);
  }

  static RecordModel? get me => pb.authStore.record;
  static bool get isAdmin => me?.getStringValue('role') == 'admin';
  static String get myId => me?.id ?? '';

  static Uri fileUrl(RecordModel r, String field, {String? thumb}) {
    final name = r.getStringValue(field);
    if (name.isEmpty) return Uri();
    return fileUrlByName(r, name, thumb: thumb);
  }

  static Uri fileUrlByName(RecordModel r, String filename, {String? thumb}) {
    if (isDemo) {
      // uploaded files live in memory in demo mode and are served as data: URIs
      return DemoServer.instance.fileUri(r.collectionName, r.id, filename) ?? Uri();
    }
    return pb.files.getURL(r, filename, thumb: thumb, token: _isPrivate(r, filename) ? _fileToken : null);
  }

  // ---- private files (results, voice notes, chat attachments, letterheads)
  // The server only hands them out with a short-lived token of somebody who may see the record.

  static String? _fileToken;
  static DateTime _fileTokenAt = DateTime(2000);

  static bool _isPrivate(RecordModel r, String filename) =>
      r.collectionName == 'orders' ||
      r.collectionName == 'messages' ||
      (r.collectionName == 'users' && filename == r.getStringValue('letterhead'));

  /// Gets a new file token when the current one is getting old (the server's lasts 30 minutes).
  /// Call before showing or opening a private file.
  static Future<void> ensureFileToken() async {
    if (isDemo || !pb.authStore.isValid) return;
    if (_fileToken != null && DateTime.now().difference(_fileTokenAt) < const Duration(minutes: 10)) return;
    try {
      _fileToken = await pb.files.getToken();
      _fileTokenAt = DateTime.now();
    } catch (_) {
      // offline: the old token (if any) stays; the file simply does not load until reconnected
    }
  }

  static void forgetFileToken() {
    _fileToken = null;
    _fileTokenAt = DateTime(2000);
  }

  static Future<List<int>> download(Uri url) async {
    if (url.scheme == 'data') return UriData.fromUri(url).contentAsBytes();
    final res = await http.get(url);
    if (res.statusCode >= 400) throw Exception('download failed: ${res.statusCode}');
    return res.bodyBytes;
  }

  // ------------------------------------------------------------ sign-in
  // Clinics: mobile + password. An SMS code is needed only to sign up or to reset a forgotten
  // password ([SmsPurpose]). The lab admin uses the admin ID + password.

  static Future<void> signIn(String identity, String password) async {
    forgetFileToken();
    await pb.collection('users').authWithPassword(identity, password);
  }

  /// Sends a 5-digit code by SMS.
  static Future<void> requestCode(String mobile, SmsPurpose purpose) =>
      pb.send('/api/melopet/auth/request-code', method: 'POST', body: {'mobile': mobile, 'purpose': purpose.name});

  /// Verifies the code and returns the proof needed for the next step.
  static Future<String> verifyCode(String mobile, String code, SmsPurpose purpose) async {
    final r = await pb.send<Map<String, dynamic>>(
      '/api/melopet/auth/verify',
      method: 'POST',
      body: {'mobile': mobile, 'code': code, 'purpose': purpose.name},
    );
    return '${r['proof']}';
  }

  /// Sets a new password for a forgotten one and signs in.
  static Future<void> resetPassword(String mobile, String proof, String password) async {
    final r = await pb.send<Map<String, dynamic>>(
      '/api/melopet/auth/reset-password',
      method: 'POST',
      body: {'mobile': mobile, 'proof': proof, 'password': password, 'passwordConfirm': password},
    );
    pb.authStore.save('${r['token']}', RecordModel.fromJson(Map<String, dynamic>.from(r['record'] as Map)));
  }

  static Future<void> refreshMe() async {
    if (!pb.authStore.isValid) return;
    await pb.collection('users').authRefresh();
  }

  /// Human readable error message (server messages are already Persian).
  static String error(Object e) {
    if (e is ClientException) {
      if (e.statusCode == 0) return 'ارتباط با سرور برقرار نشد. اتصال اینترنت را بررسی کنید.';
      final data = e.response['data'];
      if (data is Map && data.isNotEmpty) {
        final first = data.values.first;
        if (first is Map && first['message'] != null) {
          return '${data.keys.first}: ${first['message']}';
        }
      }
      final msg = e.response['message']?.toString() ?? '';
      if (e.statusCode == 400 && msg.contains('authenticate')) {
        return 'شماره موبایل یا رمز عبور اشتباه است.';
      }
      return msg.isNotEmpty ? msg : 'خطای سرور (${e.statusCode})';
    }
    return e.toString();
  }
}
