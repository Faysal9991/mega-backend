import 'dart:io';
import 'dart:typed_data';
import 'dart:ui' as ui;
import 'package:flutter/rendering.dart';
import 'package:flutter/widgets.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:flutter_svga/flutter_svga.dart';

void main() {
  testWidgets('server-approved SVGA decodes and paints real animation frames', (
    tester,
  ) async {
    for (final name in ['overlay', 'vehicle', 'white']) {
      final movie = await tester.runAsync(
        () => SVGAParser.shared.decodeFromBuffer(
          File('assets/$name.svga').readAsBytesSync(),
        ),
      );
      expect(movie, isNotNull);
      expect(movie!.version, '2.0');
      expect(movie.params.frames, 3);
      expect(movie.params.fps, 10);
      final controller = SVGAAnimationController(vsync: tester)
        ..videoItem = movie;
      final key = GlobalKey();
      await tester.pumpWidget(
        Directionality(
          textDirection: TextDirection.ltr,
          child: Center(
            child: RepaintBoundary(
              key: key,
              child: SizedBox(
                width: 16,
                height: 16,
                child: SVGAImage(
                  controller,
                  fit: BoxFit.fill,
                  filterQuality: FilterQuality.none,
                  allowDrawingOverflow: false,
                  clearsAfterStop: false,
                ),
              ),
            ),
          ),
        ),
      );
      Future<Uint8List> frame(int index) async {
        controller.value = (index + 0.1) / 3;
        await tester.pump();
        return (await tester.runAsync(() async {
          final image =
              await (key.currentContext!.findRenderObject()
                      as RenderRepaintBoundary)
                  .toImage(pixelRatio: 1);
          final bytes = (await image.toByteData(
            format: ui.ImageByteFormat.rawStraightRgba,
          ))!.buffer.asUint8List();
          image.dispose();
          return bytes;
        }))!;
      }

      final first = await frame(0);
      final reference = (await tester.runAsync(() async {
        final codec = await ui.instantiateImageCodec(
          File('assets/$name.png').readAsBytesSync(),
        );
        final image = (await codec.getNextFrame()).image;
        final bytes = (await image.toByteData(
          format: ui.ImageByteFormat.rawStraightRgba,
        ))!.buffer.asUint8List();
        image.dispose();
        codec.dispose();
        return bytes;
      }))!;
      expect(first.length, reference.length);
      for (var i = 0; i < first.length; i++) {
        expect(
          (first[i] - reference[i]).abs(),
          lessThanOrEqualTo(1),
          reason: '$name preview channel $i',
        );
      }
      final second = await frame(1);
      if (name != 'white') {
        expect(
          second,
          isNot(orderedEquals(first)),
          reason: '$name was flattened',
        );
        expect(second[(8 * 16 + 8) * 4 + 3], inInclusiveRange(126, 128));
      } else {
        expect(first[0], 255);
        expect(first[1], 255);
        expect(first[2], 255);
        expect(first[3], inInclusiveRange(159, 161));
      }
      await tester.pumpWidget(const SizedBox.shrink());
      controller.dispose();
    }
  });
}
