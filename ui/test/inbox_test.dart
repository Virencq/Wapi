import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:wapi_ui/business_inbox.dart';

void main() {
  for (final w in [320.0, 1024.0]) {
    testWidgets('Privacy disclosure and open chat at width $w', (tester) async {
      var taps = 0;
      await tester.pumpWidget(
        MaterialApp(
          home: Scaffold(
            body: SizedBox(
              width: w,
              child: BusinessInbox(
                openRoom: () {
                  taps++;
                },
              ),
            ),
          ),
        ),
      );
      expect(find.textContaining('connected apps'), findsOneWidget);
      expect(find.textContaining('not end-to-end encrypted'), findsOneWidget);
      expect(taps, 0);
      await tester.tap(find.text('Business inbox'));
      await tester.pumpAndSettle();
      expect(taps, 1);
    });
  }
}
