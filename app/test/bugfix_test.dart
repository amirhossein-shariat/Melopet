// Regression tests for problems found while reviewing the app.
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_localizations/flutter_localizations.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:melopet/screens/admin/conversations_screen.dart';
import 'package:melopet/screens/admin/promotion_edit_screen.dart';
import 'package:melopet/screens/shared/notifications_screen.dart';
import 'package:melopet/screens/shared/orders_screen.dart';
import 'package:melopet/services/api.dart';
import 'package:melopet/services/demo/demo_server.dart';
import 'package:melopet/state/app_state.dart';
import 'package:melopet/theme.dart';
import 'package:pocketbase/pocketbase.dart';
import 'package:provider/provider.dart';
import 'package:shared_preferences/shared_preferences.dart';

void main() {
  setUpAll(() async {
    TestWidgetsFlutterBinding.ensureInitialized();
    final messenger = TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger;
    messenger.setMockMethodCallHandler(const MethodChannel('com.llfbandit.record/messages'), (call) async => null);
    SharedPreferences.setMockInitialValues({kDemoKey: true});
    await Api.init();
  });

  Future<void> settle(WidgetTester t) async {
    for (var i = 0; i < 6; i++) {
      await t.runAsync(() => Future.delayed(const Duration(milliseconds: 40)));
      await t.pump(const Duration(milliseconds: 250));
    }
  }

  Future<void> open(WidgetTester t, Widget screen, {required bool admin, void Function()? arrange}) async {
    await t.runAsync(() async {
      DemoServer.instance.reset();
      arrange?.call();
      await Api.pb.collection('users').authWithPassword(admin ? 'melopet' : '09121111111', admin ? 'melopet-admin-1234' : 'demo1234');
    });
    t.view.physicalSize = const Size(393, 1200);
    t.view.devicePixelRatio = 1.0;
    await t.pumpWidget(
      ChangeNotifierProvider.value(
        value: AppState(),
        child: MaterialApp(
          theme: buildTheme(Brightness.light),
          locale: const Locale('fa', 'IR'),
          supportedLocales: const [Locale('fa', 'IR')],
          localizationsDelegates: const [
            GlobalMaterialLocalizations.delegate,
            GlobalWidgetsLocalizations.delegate,
            GlobalCupertinoLocalizations.delegate,
          ],
          home: screen,
        ),
      ),
    );
    await settle(t);
  }

  Future<void> close(WidgetTester t) async {
    await t.pumpWidget(const SizedBox());
    for (var i = 0; i < 4; i++) {
      await t.pump(const Duration(milliseconds: 100));
    }
    await t.runAsync(() async {
      try {
        await Api.pb.realtime.unsubscribe().timeout(const Duration(seconds: 2));
      } catch (_) {}
      DemoServer.instance.reset();
    });
    await t.pump(const Duration(minutes: 6));
  }

  testWidgets('editing an expired offer opens the calendar (it used to crash)', (t) async {
    final expired = RecordModel({
      'id': 'p1',
      'title': 'تخفیف قدیمی',
      'discount_percent': 10,
      'code': 'OLD',
      'valid_until': DateTime.now().subtract(const Duration(days: 30)).toUtc().toIso8601String(),
      'active': true,
    });
    await open(t, PromotionEditScreen(promo: expired), admin: true);
    await t.tap(find.byIcon(Icons.event_rounded));
    await t.pump(const Duration(milliseconds: 500));
    expect(t.takeException(), isNull);
    expect(find.byType(DatePickerDialog), findsOneWidget);
    await close(t);
  });

  testWidgets('new notifications are marked as new (they never were)', (t) async {
    await Api.prefs.setString('notif_seen', '2000-01-01 00:00:00');
    await open(t, const NotificationsScreen(), admin: false);
    final dots = find.byWidgetPredicate((w) => w is Container && w.constraints == BoxConstraints.tight(const Size(8, 8)));
    expect(dots, findsWidgets);
    await close(t);
  });

  testWidgets('a partner without a name does not crash the admin inbox', (t) async {
    await open(
      t,
      const Scaffold(body: ConversationsScreen()),
      admin: true,
      arrange: () {
        for (final u in DemoServer.instance.col('users').where((u) => u['role'] == 'clinic')) {
          u['clinic_name'] = '';
          u['logo'] = '';
        }
      },
    );
    expect(t.takeException(), isNull);
    expect(find.text('?'), findsWidgets);
    await close(t);
  });

  testWidgets('order search accepts quotes and backslashes, and quick reloads do not duplicate orders', (t) async {
    await open(t, const Scaffold(body: OrdersScreen()), admin: true);
    final field = find.byType(TextField).first;
    for (final q in [r'a\', 'a"b', "o'hara"]) {
      await t.enterText(field, q);
      await t.testTextInput.receiveAction(TextInputAction.done);
      await settle(t);
      expect(t.takeException(), isNull, reason: q);
      expect(find.byType(SnackBar), findsNothing, reason: 'no query error for $q');
    }
    await t.enterText(field, '');
    await t.testTextInput.receiveAction(TextInputAction.done);
    await t.testTextInput.receiveAction(TextInputAction.done);
    await settle(t);
    final codes = t.widgetList<Text>(find.textContaining('MP-')).map((w) => w.data).toList();
    expect(codes.toSet().length, codes.length, reason: 'no order is listed twice: $codes');
    await close(t);
  });
}
