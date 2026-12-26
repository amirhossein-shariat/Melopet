import 'package:flutter/foundation.dart' show kDebugMode;
import 'package:flutter/material.dart';
import 'package:pocketbase/pocketbase.dart' show ClientException;
import 'package:provider/provider.dart';

import '../../services/api.dart';
import '../../state/app_state.dart';
import '../../theme.dart';
import '../../utils/format.dart';
import '../../widgets/exit_guard.dart';
import '../../widgets/form_bits.dart';
import '../../widgets/glass.dart';
import '../../widgets/logo.dart';
import 'phone_step_screen.dart';

/// One login screen for everyone: clinics with mobile number + password, the lab with its
/// admin ID + password. Sign-up and "forgot password" verify the mobile number by SMS.
class LoginScreen extends StatefulWidget {
  const LoginScreen({super.key});
  @override
  State<LoginScreen> createState() => _LoginScreenState();
}

class _LoginScreenState extends State<LoginScreen> {
  final _id = TextEditingController();
  final _pass = TextEditingController();
  final _form = GlobalKey<FormState>();
  bool _loading = false;
  bool _obscure = true;

  static final _mobileRe = RegExp(r'^09\d{9}$');
  static final _adminIdRe = RegExp(r'^[a-zA-Z][a-zA-Z0-9_.\-]{2,}$');

  String get _value => enNum(_id.text.trim());

  Future<void> _submit() async {
    if (!validateForm(context, _form)) return;
    setState(() => _loading = true);
    try {
      await Api.signIn(_value, enNum(_pass.text));
      if (mounted) await context.read<AppState>().onLoggedIn();
    } catch (e) {
      if (mounted) {
        final wrong = e is ClientException && e.statusCode == 400;
        toast(context, wrong ? 'شماره موبایل (یا شناسه) یا رمز عبور اشتباه است' : Api.error(e), error: true);
      }
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  void _phoneStep(SmsPurpose purpose) => Navigator.push(
    context,
    MaterialPageRoute(
      builder: (_) => PhoneStepScreen(purpose: purpose, initialMobile: _mobileRe.hasMatch(_value) ? _value : ''),
    ),
  );

  /// Demo only: one-tap sign-in with a sample account.
  Future<void> _quick(String id, String password) async {
    setState(() => _loading = true);
    try {
      await Api.pb.collection('users').authWithPassword(id, password);
      if (mounted) await context.read<AppState>().onLoggedIn();
    } catch (e) {
      if (mounted) toast(context, Api.error(e), error: true);
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  /// Developer (debug) builds only: point the app at another server or at the built-in demo.
  Future<void> _serverDialog() async {
    final c = TextEditingController(text: Api.serverUrl(Api.prefs));
    final choice = await showDialog<String>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('تنظیمات اتصال'),
        content: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            const Text('آدرس سرور', style: TextStyle(fontWeight: FontWeight.w700)),
            const SizedBox(height: 8),
            TextField(
              controller: c,
              textDirection: TextDirection.ltr,
              decoration: const InputDecoration(hintText: 'https://api.example.com'),
            ),
            const SizedBox(height: 16),
            OutlinedButton.icon(
              onPressed: () => Navigator.pop(ctx, 'demo'),
              icon: const Icon(Icons.science_rounded),
              label: Text(Api.isDemo ? 'خروج از حالت نمایشی' : 'حالت نمایشی (بدون سرور)'),
            ),
          ],
        ),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx), child: const Text('انصراف')),
          FilledButton(onPressed: () => Navigator.pop(ctx, 'save'), child: const Text('ذخیره')),
        ],
      ),
    );
    if (choice == null || !mounted) return;
    if (choice == 'demo') {
      await Api.setDemo(!Api.isDemo);
    } else {
      await Api.setDemo(false);
      await Api.setServer(c.text);
    }
    if (mounted) {
      await context.read<AppState>().loadSettings();
      if (mounted) toast(context, choice == 'demo' && Api.isDemo ? 'حالت نمایشی فعال شد' : 'تنظیم شد');
    }
  }

  @override
  Widget build(BuildContext context) {
    final cs = Theme.of(context).colorScheme;
    return ExitGuard(
      child: MPScaffold(
        body: SafeArea(
          child: Center(
            child: SingleChildScrollView(
              padding: const EdgeInsets.all(24),
              child: ConstrainedBox(
                constraints: const BoxConstraints(maxWidth: 440),
                child: Form(
                  key: _form,
                  child: Column(
                    children: [
                      Reveal(
                        index: 0,
                        child: GestureDetector(
                          onLongPress: kDebugMode ? _serverDialog : null,
                          child: const MelopetLogo(size: 96, withText: true),
                        ),
                      ),
                      const SizedBox(height: 12),
                      Text('پنل همکاران آزمایشگاه دامپزشکی', style: TextStyle(color: cs.onSurface.withValues(alpha: .78))),
                      const SizedBox(height: 28),
                      Reveal(
                        index: 1,
                        child: Glass(
                          padding: const EdgeInsets.all(20),
                          child: Column(
                            crossAxisAlignment: CrossAxisAlignment.stretch,
                            children: [
                              const Text('ورود', style: TextStyle(fontSize: 18, fontWeight: FontWeight.w800)),
                              const SizedBox(height: 16),
                              TextFormField(
                                key: const Key('login-id'),
                                controller: _id,
                                keyboardType: TextInputType.visiblePassword,
                                autocorrect: false,
                                textDirection: TextDirection.ltr,
                                textInputAction: TextInputAction.next,
                                decoration: const InputDecoration(
                                  labelText: 'شماره موبایل',
                                  hintText: '09xxxxxxxxx',
                                  prefixIcon: Icon(Icons.phone_iphone_rounded),
                                ),
                                validator: (v) {
                                  final s = enNum(v?.trim() ?? '');
                                  // clinics: mobile number — lab admin: dedicated admin ID
                                  return _mobileRe.hasMatch(s) || _adminIdRe.hasMatch(s) ? null : 'شماره موبایل معتبر نیست';
                                },
                              ),
                              const SizedBox(height: 12),
                              TextFormField(
                                key: const Key('login-password'),
                                controller: _pass,
                                obscureText: _obscure,
                                textDirection: TextDirection.ltr,
                                decoration: InputDecoration(
                                  labelText: 'رمز عبور',
                                  prefixIcon: const Icon(Icons.lock_rounded),
                                  suffixIcon: IconButton(
                                    icon: Icon(_obscure ? Icons.visibility_rounded : Icons.visibility_off_rounded),
                                    onPressed: () => setState(() => _obscure = !_obscure),
                                  ),
                                ),
                                validator: (v) => (v ?? '').isEmpty ? 'رمز عبور را وارد کنید' : null,
                                onFieldSubmitted: (_) => _submit(),
                              ),
                              Align(
                                alignment: AlignmentDirectional.centerEnd,
                                child: TextButton(
                                  onPressed: () => _phoneStep(SmsPurpose.reset),
                                  child: const Text('رمز را فراموش کرده‌ام'),
                                ),
                              ),
                              const SizedBox(height: 4),
                              GradientButton(label: 'ورود', icon: Icons.login_rounded, loading: _loading, onPressed: _submit),
                            ],
                          ),
                        ),
                      ),
                      const SizedBox(height: 16),
                      Reveal(
                        index: 2,
                        child: Glass(
                          padding: const EdgeInsets.all(14),
                          child: Column(
                            crossAxisAlignment: CrossAxisAlignment.stretch,
                            children: [
                              const Text(
                                'هنوز حساب ندارید؟ کلینیک یا بیمارستان خود را یک بار ثبت‌نام کنید.',
                                style: TextStyle(fontSize: 12.5, height: 1.7),
                              ),
                              const SizedBox(height: 10),
                              OutlinedButton.icon(
                                onPressed: () => _phoneStep(SmsPurpose.signup),
                                icon: const Icon(Icons.person_add_alt_1_rounded),
                                label: const Text('ثبت‌نام همکار جدید'),
                              ),
                            ],
                          ),
                        ),
                      ),
                      if (Api.isDemo) ...[
                        const SizedBox(height: 16),
                        Glass(
                          tint: MP.lavender.withValues(alpha: .22),
                          padding: const EdgeInsets.all(14),
                          child: Column(
                            crossAxisAlignment: CrossAxisAlignment.stretch,
                            children: [
                              const Row(
                                children: [
                                  Icon(Icons.science_rounded, size: 20),
                                  SizedBox(width: 8),
                                  Text('نسخه نمایشی', style: TextStyle(fontWeight: FontWeight.w900)),
                                ],
                              ),
                              const SizedBox(height: 4),
                              const Text(
                                'داده‌ها نمونه‌اند و با رفرش صفحه به حالت اول برمی‌گردند. برای دیدن هر بخش یکی از دو ورود سریع زیر را بزنید. '
                                'ثبت‌نام نمایشی: هر شماره ۰۹... و کد ۱۱۱۱۱.',
                                style: TextStyle(fontSize: 12.5, height: 1.7),
                              ),
                              const SizedBox(height: 10),
                              Row(
                                children: [
                                  Expanded(
                                    child: OutlinedButton.icon(
                                      onPressed: _loading ? null : () => _quick('09121111111', 'demo1234'),
                                      icon: const Icon(Icons.local_hospital_rounded),
                                      label: const Text('پنل کلینیک'),
                                    ),
                                  ),
                                  const SizedBox(width: 8),
                                  Expanded(
                                    child: OutlinedButton.icon(
                                      onPressed: _loading ? null : () => _quick('melopet', 'melopet-admin-1234'),
                                      icon: const Icon(Icons.admin_panel_settings_rounded),
                                      label: const Text('پنل مدیر'),
                                    ),
                                  ),
                                ],
                              ),
                            ],
                          ),
                        ),
                      ],
                    ],
                  ),
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }
}
