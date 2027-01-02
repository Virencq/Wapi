import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:wapi_ui/wapi_phone_contacts.dart';

class FakeContacts implements PhoneContactActions {
  int created = 0;
  int edited = 0;
  bool fail = false;

  @override
  Future<void> create() async {
    if (fail) throw StateError('unavailable');
    created++;
  }

  @override
  Future<void> pickAndEdit() async {
    edited++;
  }
}

void main() {
  testWidgets('contact menu delegates only after the selected action', (
    tester,
  ) async {
    final fake = FakeContacts();
    await tester.pumpWidget(
      MaterialApp(
        home: Scaffold(
          appBar: AppBar(actions: [WapiPhoneContactsButton(actions: fake)]),
        ),
      ),
    );
    expect(fake.created, 0);
    await tester.tap(find.byTooltip('Phone contacts'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Add phone contact'));
    await tester.pumpAndSettle();
    expect(fake.created, 1);
    expect(fake.edited, 0);
    await tester.tap(find.byTooltip('Phone contacts'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Edit phone contact'));
    await tester.pumpAndSettle();
    expect(fake.edited, 1);
    fake.fail = true;
    await tester.tap(find.byTooltip('Phone contacts'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Add phone contact'));
    await tester.pumpAndSettle();
    expect(find.text('Could not open phone contacts.'), findsOneWidget);
  });
}
