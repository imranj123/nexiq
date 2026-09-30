import 'package:flutter/material.dart';
import 'package:flutter/rendering.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nexiq_player/widgets/nearby_mark.dart';

// The "Bring your phone close" loop ran at 30 fps on a Pi 3 because every
// frame repainted the whole page (gradient, text, shadowed buttons) and the
// badge's colour filters. Its layers keep that work to the moving parts.
void main() {
  testWidgets('the loop repaints its own layer, not the page or the badge',
      (tester) async {
    const page = Key('page');
    await tester.pumpWidget(
      const MaterialApp(
        home: RepaintBoundary(
          key: page,
          child: Center(child: NearbyMark()),
        ),
      ),
    );
    await tester.pump(const Duration(milliseconds: 16));

    RenderRepaintBoundary boundaryOf(Finder f) =>
        tester.renderObject<RenderRepaintBoundary>(f);
    final pageLayer = boundaryOf(find.byKey(page));
    final boundaries = find.descendant(
      of: find.byType(NearbyMark),
      matching: find.byType(RepaintBoundary),
    );
    // The scene, then the badge, then the phone.
    final scene = boundaryOf(boundaries.at(0));
    final badge = boundaryOf(boundaries.at(1));

    final pageBefore = pageLayer.debugSymmetricPaintCount +
        pageLayer.debugAsymmetricPaintCount;
    // Symmetric: repainted along with its parent. Asymmetric is the parent
    // repainting around the badge's cached layer, which is the point.
    final badgeBefore = badge.debugSymmetricPaintCount;
    final sceneBefore =
        scene.debugSymmetricPaintCount + scene.debugAsymmetricPaintCount;

    for (var i = 0; i < 120; i++) {
      await tester.pump(const Duration(milliseconds: 16));
    }

    final pageAfter = pageLayer.debugSymmetricPaintCount +
        pageLayer.debugAsymmetricPaintCount;
    final badgeAfter = badge.debugSymmetricPaintCount;
    final sceneAfter =
        scene.debugSymmetricPaintCount + scene.debugAsymmetricPaintCount;

    expect(sceneAfter - sceneBefore, greaterThan(100),
        reason: 'the scene animates every frame');
    expect(pageAfter - pageBefore, 0,
        reason: 'the page around it is never repainted');
    expect(badgeAfter - badgeBefore, lessThan(10),
        reason: 'the badge only repaints when its glow steps');
  });

  // While a phone is connected and the screen joins Wi-Fi and the fleet, the
  // mark keeps moving: a still one read as a player that had hung.
  testWidgets('a linked mark keeps moving, with the phone docked',
      (tester) async {
    await tester.pumpWidget(
      const MaterialApp(home: Center(child: NearbyMark(linked: true))),
    );
    await tester.pump(const Duration(milliseconds: 16));
    final boundaries = find.descendant(
      of: find.byType(NearbyMark),
      matching: find.byType(RepaintBoundary),
    );
    final scene = tester.renderObject<RenderRepaintBoundary>(boundaries.at(0));
    int paints() =>
        scene.debugSymmetricPaintCount + scene.debugAsymmetricPaintCount;
    Opacity phone() => tester.widget<Opacity>(find.descendant(
        of: find.byType(NearbyMark), matching: find.byType(Opacity)));

    final before = paints();
    for (var i = 0; i < 120; i++) {
      await tester.pump(const Duration(milliseconds: 40));
      expect(phone().opacity, 1, reason: 'the phone never leaves');
    }
    expect(paints() - before, greaterThan(100),
        reason: 'the ripples and the glow go on');
  });
}
