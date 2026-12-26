// The real screens: sign in with a password, forgot password by SMS code, and no test or
// developer shortcuts for a normal user.
import 'package:flutter/material.dart';
import 'package:flutter_localizations/flutter_localizations.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:melopet/screens/auth/login_screen.dart';
import 'package:melopet/services/api.dart';
import 'package:melopet/services/demo/demo_server.dart';
import 'package:melopet/state/app_state.dart';
import 'package:melopet/theme.dart';
import 'package:provider/provider.dart';
import 'package:shared_preferences/shared_preferences.dart';

void main() {
  setUpAll(() async {
    TestWidgetsFlutterBinding.ensureInitialized();
    SharedPreferences.setMockInitialValues({kDemoKey: true});
    await Api.init();
  });

  Future<void> settle(WidgetTester t) async {
    for (var i = 0; i < 6; i++) {
      await t.runAsync(() => Future.delayed(const Duration(milliseconds: 40)));
      await t.pump(const Duration(milliseconds: 250));
    }
  }

  // close the realtime stream opened by the sign-in before the test ends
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

  Future<void> pumpLogin(WidgetTester t) async {
    await t.runAsync(() async {
      DemoServer.instance.reset();
      Api.pb.authStore.clear();
    });
    t.view.physicalSize = const Size(393, 1400);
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
          home: const LoginScreen(),
        ),
      ),
    );
    await settle(t);
  }

  testWidgets('sign-in asks for mobile and password; a wrong password is refused', (t) async {
    await pumpLogin(t);
    await t.enterText(find.byKey(const Key('login-id')), '09121111111');
    await t.enterText(find.byKey(const Key('login-password')), 'not-this-one');
    await t.tap(find.text('ورود').last);
    await settle(t);
    expect(find.textContaining('رمز عبور اشتباه است'), findsOneWidget);
    expect(Api.pb.authStore.isValid, false);

    // Persian digits from a Persian keyboard work too
    await t.enterText(find.byKey(const Key('login-password')), 'demo۱۲۳۴');
    await t.tap(find.text('ورود').last);
    await settle(t);
    expect(Api.pb.authStore.isValid, true);
    await close(t);
  });

  testWidgets('forgot password: SMS code, then a new password, then signed in', (t) async {
    await pumpLogin(t);
    await t.enterText(find.byKey(const Key('login-id')), '09121111111');
    await t.tap(find.text('رمز را فراموش کرده‌ام'));
    await settle(t);
    expect(find.text('۰۹۱۲۱۱۱۱۱۱۱'), findsNothing);
    await t.tap(find.text('دریافت کد تایید'));
    await settle(t);
    await t.enterText(find.byType(TextField).last, DemoServer.testCode);
    await settle(t);
    expect(find.text('رمز عبور جدید'), findsOneWidget);
    await t.enterText(find.widgetWithText(TextFormField, 'رمز جدید *'), 'brand-new-pass');
    await t.enterText(find.widgetWithText(TextFormField, 'تکرار رمز جدید *'), 'brand-new-pass');
    await t.tap(find.text('ذخیره و ورود'));
    await settle(t);
    expect(Api.pb.authStore.isValid, true);
    final user = DemoServer.instance.col('users').firstWhere((u) => u['mobile'] == '09121111111');
    expect(user['password'], 'brand-new-pass');
    await close(t);
  });
}
