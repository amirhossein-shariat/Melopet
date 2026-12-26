import 'package:flutter/material.dart';

import '../../services/api.dart';
import '../../utils/format.dart';
import '../../widgets/form_bits.dart';
import '../../widgets/glass.dart';
import 'code_screen.dart';

/// First step of sign-up and of "forgot password": enter the mobile number, get an SMS code.
class PhoneStepScreen extends StatefulWidget {
  final SmsPurpose purpose;
  final String initialMobile;
  const PhoneStepScreen({super.key, required this.purpose, this.initialMobile = ''});
  @override
  State<PhoneStepScreen> createState() => _PhoneStepScreenState();
}

class _PhoneStepScreenState extends State<PhoneStepScreen> {
  late final _mobile = TextEditingController(text: widget.initialMobile);
  final _form = GlobalKey<FormState>();
  bool _loading = false;

  bool get _signup => widget.purpose == SmsPurpose.signup;

  @override
  void dispose() {
    _mobile.dispose();
    super.dispose();
  }

  Future<void> _send() async {
    if (!validateForm(context, _form)) return;
    final mobile = enNum(_mobile.text.trim());
    setState(() => _loading = true);
    try {
      await Api.requestCode(mobile, widget.purpose);
      if (!mounted) return;
      await Navigator.push(
        context,
        MaterialPageRoute(
          builder: (_) => CodeScreen(mobile: mobile, purpose: widget.purpose),
        ),
      );
    } catch (e) {
      if (mounted) toast(context, Api.error(e), error: true);
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final cs = Theme.of(context).colorScheme;
    return MPScaffold(
      title: _signup ? 'ثبت‌نام همکار' : 'فراموشی رمز عبور',
      body: SafeArea(
        child: Center(
          child: SingleChildScrollView(
            padding: const EdgeInsets.all(24),
            child: ConstrainedBox(
              constraints: const BoxConstraints(maxWidth: 440),
              child: Form(
                key: _form,
                child: Glass(
                  padding: const EdgeInsets.all(20),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    children: [
                      const Center(child: GlassIcon(Icons.sms_rounded, size: 64)),
                      const SizedBox(height: 14),
                      Text(
                        _signup
                            ? 'شماره موبایلی را که با آن وارد برنامه می‌شوید بنویسید. یک کد تایید برایتان پیامک می‌شود.'
                            : 'شماره موبایل حساب خود را بنویسید. کد تایید پیامک می‌شود و بعد رمز جدید می‌سازید.',
                        textAlign: TextAlign.center,
                        style: TextStyle(fontSize: 13, height: 1.8, color: cs.onSurface.withValues(alpha: .78)),
                      ),
                      const SizedBox(height: 18),
                      Field(
                        _mobile,
                        'شماره موبایل',
                        icon: Icons.phone_iphone_rounded,
                        hint: '09xxxxxxxxx',
                        required: true,
                        ltr: true,
                        keyboard: TextInputType.phone,
                        validator: mobileValidator,
                      ),
                      const SizedBox(height: 6),
                      GradientButton(label: 'دریافت کد تایید', icon: Icons.send_rounded, loading: _loading, onPressed: _send),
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
