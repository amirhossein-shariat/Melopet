import 'dart:io';
import 'dart:typed_data';

import 'package:flutter_test/flutter_test.dart';
import 'package:melopet/services/demo/demo_server.dart';
import 'package:melopet/services/export.dart';
import 'package:pocketbase/pocketbase.dart';

void main() {
  setUpAll(() => TestWidgetsFlutterBinding.ensureInitialized());

  test('result PDF builds', () async {
    DemoServer.instance.reset();
    final srv = DemoServer.instance;
    RecordModel rec(Map<String, dynamic> m) => RecordModel.fromJson(m);
    final order = rec(srv.col('orders').firstWhere((o) => o['status'] == 'ready'));
    final clinic = rec(srv.col('users').firstWhere((u) => u['id'] == order.getStringValue('clinic')));
    final bytes = await Export.resultPdf(order: order, clinic: clinic);
    expect(String.fromCharCodes(bytes.take(5)), '%PDF-');
    // a damaged letterhead upload must not break the result: it falls back to the Melopet header
    final damaged = Uint8List.fromList([0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 1, 2, 3, 4]);
    final fallback = await Export.resultPdf(order: order, clinic: clinic, letterhead: damaged);
    expect(String.fromCharCodes(fallback.take(5)), '%PDF-');
    final dump = Platform.environment['PDF_DUMP'];
    if (dump != null) File('$dump/result.pdf').writeAsBytesSync(bytes);
  });
}
