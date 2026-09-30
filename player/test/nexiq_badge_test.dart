import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nexiq_player/widgets/nexiq_badge.dart';
import 'package:nexiq_player/widgets/nexiq_mark_paths.dart';

void main() {
  test('the badge fills its cookie and cuts the planes out', () {
    final b = badgePath.getBounds();
    // Nine lobes reach 46 * 1.08 from the centre of a 100 x 100 canvas, one
    // pointing straight up; the rest stays inside the canvas.
    expect(b.top, closeTo(50 - 49.7, 0.2));
    expect(b.left, greaterThanOrEqualTo(0));
    expect(b.right, lessThanOrEqualTo(100));
    expect(b.bottom, lessThanOrEqualTo(100));
    // Inside a lobe, but outside the mark: filled.
    expect(badgePath.contains(const Offset(50, 10)), isTrue);
    // On the front plane, and on the rear fin: cut out.
    final front = parseBadgePath(badgeFront).getBounds();
    final rear = parseBadgePath(badgeRear).getBounds();
    expect(
        badgePath.contains(front.centerLeft + const Offset(1.5, 0)), isFalse);
    expect(badgePath.contains(rear.topRight + const Offset(-1, 4)), isFalse);
  });

  test('refuses path commands it does not know', () {
    expect(() => parseBadgePath('M 0 0 Q 1 1 2 2'), throwsFormatException);
  });

  testWidgets('draws at the size it is given', (tester) async {
    await tester.pumpWidget(
        const Center(child: NexiqBadge(size: 120, color: Colors.black)));
    expect(tester.getSize(find.byType(NexiqBadge)), const Size(120, 120));
  });
}
