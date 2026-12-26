// The whole business flow against a REAL Melopet server (not the built-in demo), through the same
// PocketBase SDK calls and app services the screens use. Skipped unless a server is given:
//
// The test plays the SMS panel itself (to read the codes), so start the server with:
//
//   MELOPET_ADMIN_PASSWORD=... MELOPET_SMS_PROVIDER=smsir MELOPET_SMS_API_KEY=test \
//   MELOPET_SMS_TEMPLATE=1 MELOPET_SMS_BASE_URL=http://127.0.0.1:8095 ./melopet-server serve
//
//   MELOPET_E2E_URL=http://127.0.0.1:8090 MELOPET_E2E_ADMIN_PASSWORD=... \
//   MELOPET_E2E_SMS_PORT=8095 flutter test test/e2e_server_test.dart
//
// Use a throw-away server: it creates clinics, orders, payments and messages.
import 'dart:async';
import 'dart:convert';
import 'dart:io';
import 'dart:math';

import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:melopet/services/api.dart';
import 'package:melopet/services/catalog.dart';
import 'package:melopet/services/delivery.dart';
import 'package:melopet/services/export.dart';
import 'package:melopet/utils/accounting.dart';
import 'package:melopet/utils/results.dart';
import 'package:pocketbase/pocketbase.dart';

// a real 1×1 PNG (the server checks the file type by content)
final _png = base64Decode('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAIAAACQd1PeAAAADElEQVR4nGP4suwAAATsAlsdz+WzAAAAAElFTkSuQmCC');
http.MultipartFile _image(String field) => http.MultipartFile.fromBytes(field, _png, filename: '$field.png');

void main() {
  final url = Platform.environment['MELOPET_E2E_URL'];
  final adminPassword = Platform.environment['MELOPET_E2E_ADMIN_PASSWORD'] ?? '';
  final smsPort = int.tryParse(Platform.environment['MELOPET_E2E_SMS_PORT'] ?? '') ?? 8095;

  test(
    'real server: sign-up → approval → order → results → statement → payment → chat',
    () async {
      // PDF fonts need the asset bundle; the test binding would block real HTTP, so lift that.
      TestWidgetsFlutterBinding.ensureInitialized();
      HttpOverrides.global = null;

      // ---- a stand-in SMS panel: remembers the last code sent to each mobile
      final codes = <String, String>{};
      final panel = await HttpServer.bind('127.0.0.1', smsPort);
      panel.listen((req) async {
        final body = jsonDecode(await utf8.decodeStream(req)) as Map;
        codes[body['mobile'] as String] = (body['parameters'] as List).first['value'] as String;
        req.response.write('{"status":1,"message":"ok"}');
        await req.response.close();
      });
      addTearDown(() => panel.close(force: true));

      final admin = PocketBase(url!);
      final clinic = PocketBase(url);
      Api.pb = clinic;
      final mobile = '0912${(1000000 + Random().nextInt(8999999))}';

      // ---- admin signs in with the admin ID and sets up the lab
      await admin.collection('users').authWithPassword('melopet', adminPassword);
      final settings = (await admin.collection('settings').getFullList()).first;
      await admin
          .collection('settings')
          .update(
            settings.id,
            body: {
              'location': {'lat': 35.7575, 'lon': 51.4105},
              'card_number': '6037990000000000',
              'card_holder': 'آزمایشگاه تست',
              'urgent_base_fee': 50000,
              'urgent_per_km': 10000,
              'urgent_min_fee': 80000,
              'pickup_interval_hours': 4,
            },
          );
      await admin.collection('promotions').create(body: {'title': 'تست', 'code': 'E2E$mobile', 'discount_percent': 10, 'active': true});

      // ---- clinic signs up: mobile verified by SMS, password of its own choosing
      await Api.requestCode(mobile, SmsPurpose.signup);
      await expectLater(
        Api.verifyCode(mobile, codes[mobile] == '00000' ? '11111' : '00000', SmsPurpose.signup),
        throwsA(isA<ClientException>()),
      );
      final proof = await Api.verifyCode(mobile, codes[mobile]!, SmsPurpose.signup);
      await clinic
          .collection('users')
          .create(
            body: {
              'mobile': mobile,
              'otp_proof': proof,
              'password': 'first-password',
              'passwordConfirm': 'first-password',
              'clinic_name': 'کلینیک آزمون',
              'doctor_name': 'دکتر آزمون',
              'clinic_type': 'clinic',
              'city': 'تهران',
              'address': 'خیابان آزمون',
              'location': {'lat': 35.7219, 'lon': 51.3347},
              'work_schedule': {
                'days': [0, 1],
                'start': '09:00',
                'end': '17:00',
                'holidays_off': true,
              },
              'working_hours': 'شنبه و یکشنبه',
              'profile_completed': true,
            },
            files: [_image('logo'), _image('letterhead')],
          );
      await Api.signIn(mobile, 'first-password');
      final me = Api.me!;
      expect(me.getBoolValue('approved'), isFalse);
      expect(me.getStringValue('logo'), isNotEmpty);
      expect((await Api.download(Api.fileUrl(me, 'logo'))).length, _png.length);
      // the letterhead is private: without a token it is refused, with one it downloads
      Api.forgetFileToken();
      await expectLater(Api.download(Api.fileUrl(me, 'letterhead')), throwsException);
      await Api.ensureFileToken();
      expect((await Api.download(Api.fileUrl(me, 'letterhead'))).length, _png.length);

      // a clinic cannot promote itself or move to another mobile number
      for (final body in [
        {'approved': true},
        {'role': 'admin'},
        {'mobile': '09120000009'},
      ]) {
        await expectLater(clinic.collection('users').update(me.id, body: body), throwsA(isA<ClientException>()), reason: '$body');
      }
      // unapproved clinics cannot order yet
      final catalog = await Catalog.load();
      expect(catalog.length, greaterThan(40));
      final cbc = catalog.firstWhere((c) => c.code == 'CBC');
      final base = {
        'tests': [cbc.id],
        'pet_name': 'ملو',
        'species': 'dog',
        'owner_name': 'صاحب آزمون',
        'clinical_notes': 'تب',
      };
      await expectLater(clinic.send('/api/melopet/orders', method: 'POST', body: base), throwsA(isA<ClientException>()));
      await admin.collection('users').update(me.id, body: {'approved': true});

      // realtime: the clinic is told about changes without refreshing
      final gotNotification = Completer<String>();
      await clinic.collection('notifications').subscribe('*', (e) {
        if (e.action == 'create' && e.record!.getStringValue('type') == 'result' && !gotNotification.isCompleted) {
          gotNotification.complete(e.record!.getStringValue('title'));
        }
      });

      // ---- courier request with voice history, discount code and urgent delivery
      final opts = await DeliveryOptionsData.fetch(lat: 35.7219, lon: 51.3347);
      expect(opts.urgentAvailable, isTrue);
      final promo = await PromoApplied.check('e2e$mobile', [cbc.id]);
      expect(promo.discount, (cbc.price * 0.1).round());
      final created = await clinic.send<Map<String, dynamic>>(
        '/api/melopet/orders',
        method: 'POST',
        body: {
          ...base,
          'lat': 35.7219,
          'lon': 51.3347,
          'delivery': 'urgent',
          'delivery_quote': opts.quote,
          'promo_code': promo.code,
          'history_voice_seconds': 3,
        },
        files: [http.MultipartFile.fromBytes('history_voice', List.filled(64, 1), filename: 'h.m4a')],
      );
      expect(created['total'], cbc.price + opts.urgentFee);
      expect(created['discount'], promo.discount);
      final orderId = created['id'] as String;

      // ---- admin: courier → results → publish
      await admin
          .collection('orders')
          .update(orderId, body: {'status': 'courier_assigned', 'courier_name': 'پیک', 'courier_phone': '0935'});
      final tests = await admin.collection('tests').getFullList(filter: 'code = "CBC"');
      final params = (tests.first.data['parameters'] as List).map((p) => Map<String, dynamic>.from(p as Map)).toList();
      final result = TestResult(
        test: cbc.id,
        name: cbc.name,
        code: 'CBC',
        category: cbc.category,
        params: [
          for (final p in params)
            ParamResult(key: '${p['key']}', name: '${p['name']}', unit: '${p['unit']}', low: 1, high: 10, value: '42'),
        ],
      );
      await admin
          .collection('orders')
          .update(
            orderId,
            body: {
              'results': encodeResults([result]),
              'status': 'ready',
            },
          );
      expect(await gotNotification.future.timeout(const Duration(seconds: 15)), isNotEmpty);
      await clinic.collection('notifications').unsubscribe();

      // ---- clinic reads the result and builds the PDF (with its own letterhead)
      final order = await clinic.collection('orders').getOne(orderId, expand: 'clinic');
      expect(parseResults(order.data['results']).single.params, hasLength(params.length));
      final voice = await Api.download(Api.fileUrl(order, 'history_voice'));
      expect(voice, hasLength(64));
      final labSettings = (await clinic.collection('settings').getFullList()).first;
      final pdf = await Export.resultPdfFor(order, Api.me, settings: labSettings);
      expect(String.fromCharCodes(pdf.take(5)), '%PDF-');

      // ---- account: statement, card payment, lab confirms
      Future<Statement> statement() async => Statement.build(
        period: const StatementPeriod('all', 'همه', null, null),
        orders: await clinic.collection('orders').getFullList(),
        payments: await clinic.collection('payments').getFullList(),
      );
      final owed = cbc.price + opts.urgentFee - promo.discount;
      expect((await statement()).closing, owed);
      final paymentBody = {
        'clinic': me.id,
        'amount': owed,
        'method': 'card',
        'tracking_no': '123456',
        'paid_at': DateTime.now().toUtc().toIso8601String(),
      };
      await expectLater(
        clinic.collection('payments').create(body: {...paymentBody, 'status': 'confirmed'}),
        throwsA(isA<ClientException>()),
        reason: 'a clinic cannot confirm its own payment',
      );
      final pay = await clinic.collection('payments').create(body: paymentBody);
      expect(pay.getStringValue('status'), 'pending');
      expect((await statement()).closing, owed);
      await admin.collection('payments').update(pay.id, body: {'status': 'confirmed'});
      expect((await statement()).closing, 0);
      final st = await statement();
      expect((await Export.statementPdf(statement: st, clinic: Api.me!, settings: labSettings)).length, greaterThan(5000));

      // ---- chat: text + image, both sides, no delete
      final conv = RecordModel.fromJson(Map<String, dynamic>.from(await clinic.send('/api/melopet/chat/conversation') as Map));
      final msg = await clinic
          .collection('messages')
          .create(
            body: {
              'conversation': conv.id,
              'sender': me.id,
              'text': 'سلام',
              'kind': 'image',
              'file_name': 'a.png',
              'file_size': _png.length,
            },
            files: [_image('file')],
          );
      expect((await Api.download(Api.fileUrl(msg, 'file'))).length, _png.length);
      final seen = await admin.collection('messages').getFullList(filter: 'conversation = "${conv.id}"');
      expect(seen.map((m) => m.id), contains(msg.id));
      await admin
          .collection('messages')
          .create(
            body: {
              'conversation': conv.id,
              'sender': admin.authStore.record!.id,
              'text': 'سلام، دریافت شد',
              'kind': 'text',
              'reply_to': msg.id,
            },
          );
      await clinic.send('/api/melopet/chat/${conv.id}/read', method: 'POST');
      await expectLater(clinic.collection('messages').delete(msg.id), throwsA(isA<ClientException>()));
      final stats = await admin.send<Map<String, dynamic>>('/api/melopet/admin/stats');
      expect(stats['revenue'], greaterThanOrEqualTo(owed));

      // ---- later: sign in with the password; forgotten password → SMS code → new one
      clinic.authStore.clear();
      await Api.signIn(mobile, 'first-password');
      expect(Api.me!.id, me.id);
      clinic.authStore.clear();
      await expectLater(Api.requestCode(mobile, SmsPurpose.signup), throwsA(isA<ClientException>()), reason: 'already registered');
      for (var i = 0; i < 3; i++) {
        await expectLater(Api.signIn(mobile, 'wrong-password'), throwsA(isA<ClientException>()));
      }
      await Future<void>.delayed(const Duration(seconds: 21)); // server's resend pause
      await Api.requestCode(mobile, SmsPurpose.reset);
      final reset = await Api.verifyCode(mobile, codes[mobile]!, SmsPurpose.reset);
      await Api.resetPassword(mobile, reset, 'second-password');
      expect(Api.me!.id, me.id);
      await expectLater(Api.resetPassword(mobile, reset, 'third-password'), throwsA(isA<ClientException>()), reason: 'proof used once');
      await expectLater(Api.signIn(mobile, 'first-password'), throwsA(isA<ClientException>()));
      await Api.signIn(mobile, 'second-password');
    },
    skip: url == null ? 'set MELOPET_E2E_URL to run against a real server' : false,
    timeout: const Timeout(Duration(minutes: 3)),
  );
}
