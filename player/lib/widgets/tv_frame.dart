import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../services/remote_keys.dart';
import '../theme/tv.dart';
import 'nexiq_badge.dart';

/// One focusable row on a TV screen.
class TvChoice {
  const TvChoice({
    required this.label,
    this.onActivate,
    this.enabled = true,
    this.controller,
    this.fieldFocus,
  });

  final String label;
  final VoidCallback? onActivate;
  final bool enabled;

  /// When set, the focused row is a text field instead of a label.
  final TextEditingController? controller;
  final FocusNode? fieldFocus;

  bool get isField => controller != null;
}

/// Full-screen TV shell: light canvas, copy on the left, faint mark on the right.
///
/// Focus is a lifted white pill. The mark stays put. A step change fades the
/// old page out, then fades the next page in, so the two never read at once.
class TvStage extends StatefulWidget {
  const TvStage({
    super.key,
    required this.swapKey,
    required this.title,
    this.subtitle,
    this.footnote,
    this.sectionLabel,
    this.status,
    this.choices = const [],
    this.axis = Axis.vertical,
    this.onBack,
    this.onSettings,
    this.forward = true,
    this.initialFocus = 0,
    this.onFocusChanged,
    this.mark,
    this.titleSize = 40,
    this.titleHeight = 1.15,
    this.dense = true,
  });

  final String swapKey;
  final String title;
  final String? subtitle;
  final String? footnote;
  final String? sectionLabel;
  final Widget? status;
  final List<TvChoice> choices;
  final Axis axis;
  final VoidCallback? onBack;
  final VoidCallback? onSettings;
  final bool forward;
  final int initialFocus;
  final ValueChanged<int>? onFocusChanged;

  /// Right-hand picture. Defaults to the Nexiq mark.
  final Widget? mark;
  final double titleSize;
  final double titleHeight;

  /// Tighter rows. Settings uses this; setup keeps the wider list.
  final bool dense;

  @override
  State<TvStage> createState() => _TvStageState();
}

class _TvStageState extends State<TvStage> {
  final FocusNode _scope = FocusNode(debugLabel: 'tv-stage');
  final ScrollController _scroll = ScrollController();
  List<GlobalKey> _keys = [];
  int _focus = 0;
  late final RemoteKeyHandler _remote;

  @override
  void initState() {
    super.initState();
    _remote = _onRemote;
    registerRemoteKeys(_remote);
    _focus = _clamped(widget.initialFocus);
    WidgetsBinding.instance.addPostFrameCallback((_) {
      _syncFieldFocus();
      _reveal();
    });
  }

  @override
  void didUpdateWidget(TvStage oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.swapKey != widget.swapKey) {
      // The outgoing page keeps its rows' keys while it animates away; the
      // new page needs its own, or the two share GlobalKeys mid-transition.
      _keys = [];
      _focus = _clamped(widget.initialFocus);
      WidgetsBinding.instance.addPostFrameCallback((_) {
        _syncFieldFocus();
        _reveal();
      });
    } else if (_count > 0 && _focus >= _count) {
      _focus = _count - 1;
    }
  }

  @override
  void dispose() {
    unregisterRemoteKeys(_remote);
    _scope.dispose();
    _scroll.dispose();
    super.dispose();
  }

  /// The phone remote. The same moves as the keyboard, without a key event:
  /// an injected key never reaches this list on the Pi.
  void _onRemote(String name) {
    if (!mounted) return;
    final horizontal = widget.axis == Axis.horizontal;
    final next =
        horizontal ? name == 'right' || name == 'down' : name == 'down';
    final prev = horizontal ? name == 'left' || name == 'up' : name == 'up';
    if (next) {
      _move(1);
      return;
    }
    if (prev) {
      _move(-1);
      return;
    }
    if (name == 'ok') {
      _activate();
      return;
    }
    if (name == 'back' || (!horizontal && name == 'left')) {
      widget.onBack?.call();
    }
  }

  int get _count => widget.choices.length + (widget.onBack == null ? 0 : 1);

  int _clamped(int index) {
    if (_count <= 0) return 0;
    if (index < 0) return 0;
    if (index >= _count) return _count - 1;
    return index;
  }

  void _move(int delta) {
    if (_count == 0) return;
    setState(() {
      _focus = (_focus + delta) % _count;
      if (_focus < 0) _focus += _count;
    });
    widget.onFocusChanged?.call(_focus);
    _syncFieldFocus();
    _reveal();
  }

  void _focusAt(int index) {
    setState(() => _focus = _clamped(index));
    widget.onFocusChanged?.call(_focus);
    _syncFieldFocus();
    _reveal();
  }

  void _reveal() {
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (!mounted || _focus < 0 || _focus >= _keys.length) return;
      final ctx = _keys[_focus].currentContext;
      if (ctx == null || Scrollable.maybeOf(ctx) == null) return;
      Scrollable.ensureVisible(
        ctx,
        alignment: 0.5,
        duration: TvMotion.focus,
        curve: TvMotion.curve,
      );
    });
  }

  void _activate() {
    if (_count == 0) {
      widget.onSettings?.call();
      return;
    }
    if (_focus >= widget.choices.length) {
      widget.onBack?.call();
      return;
    }
    final choice = widget.choices[_focus];
    if (!choice.enabled || choice.isField) return;
    choice.onActivate?.call();
  }

  void _syncFieldFocus() {
    if (!mounted) return;
    if (_focus < widget.choices.length) {
      final field = widget.choices[_focus].fieldFocus;
      if (field != null) {
        if (!field.hasFocus) field.requestFocus();
        return;
      }
    }
    if (!_scope.hasFocus) _scope.requestFocus();
  }

  KeyEventResult _onKey(FocusNode node, KeyEvent event) {
    if (event is! KeyDownEvent && event is! KeyRepeatEvent) {
      return KeyEventResult.ignored;
    }
    final key = event.logicalKey;
    if (key == LogicalKeyboardKey.settings && widget.onSettings != null) {
      widget.onSettings!();
      return KeyEventResult.handled;
    }
    final horizontal = widget.axis == Axis.horizontal;
    final next = horizontal
        ? key == LogicalKeyboardKey.arrowRight ||
            key == LogicalKeyboardKey.arrowDown
        : key == LogicalKeyboardKey.arrowDown;
    final prev = horizontal
        ? key == LogicalKeyboardKey.arrowLeft ||
            key == LogicalKeyboardKey.arrowUp
        : key == LogicalKeyboardKey.arrowUp;
    if (next) {
      _move(1);
      return KeyEventResult.handled;
    }
    if (prev) {
      _move(-1);
      return KeyEventResult.handled;
    }
    if (!horizontal && key == LogicalKeyboardKey.arrowLeft) {
      widget.onBack?.call();
      return KeyEventResult.handled;
    }
    if (key == LogicalKeyboardKey.enter ||
        key == LogicalKeyboardKey.numpadEnter ||
        key == LogicalKeyboardKey.select ||
        key == LogicalKeyboardKey.gameButtonA) {
      _activate();
      return KeyEventResult.handled;
    }
    if (key == LogicalKeyboardKey.escape || key == LogicalKeyboardKey.goBack) {
      widget.onBack?.call();
      return KeyEventResult.handled;
    }
    return KeyEventResult.ignored;
  }

  @override
  Widget build(BuildContext context) {
    return Material(
      type: MaterialType.transparency,
      child: Focus(
        focusNode: _scope,
        autofocus: true,
        onKeyEvent: _onKey,
        child: DecoratedBox(
          decoration: tvCanvas,
          child: Stack(
            fit: StackFit.expand,
            children: [
              LayoutBuilder(
                builder: (context, constraints) {
                  final wide = constraints.maxWidth >= 800;
                  return Padding(
                    padding: const EdgeInsets.symmetric(
                        horizontal: 72, vertical: 40),
                    child: Row(
                      children: [
                        Expanded(
                          flex: 6,
                          child: Align(
                            alignment: Alignment.centerLeft,
                            child: ConstrainedBox(
                              constraints: const BoxConstraints(maxWidth: 640),
                              child: CustomScrollView(
                                slivers: [
                                  SliverFillRemaining(
                                    hasScrollBody: false,
                                    child: _copy(),
                                  ),
                                ],
                              ),
                            ),
                          ),
                        ),
                        if (wide)
                          Expanded(
                            flex: 4,
                            child:
                                Center(child: widget.mark ?? const _TvMark()),
                          ),
                      ],
                    ),
                  );
                },
              ),
              if (widget.onSettings != null)
                Positioned(
                  right: 28,
                  bottom: 16,
                  child: _SettingsGear(onPressed: widget.onSettings!),
                ),
            ],
          ),
        ),
      ),
    );
  }

  Widget _copy() {
    return AnimatedSwitcher(
      duration: TvMotion.push,
      switchInCurve: Curves.linear,
      switchOutCurve: Curves.linear,
      layoutBuilder: tvStackTopLeft,
      transitionBuilder: tvPageTransition,
      child: KeyedSubtree(
        key: ValueKey(widget.swapKey),
        child: Column(
          mainAxisAlignment: MainAxisAlignment.center,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            _titleBlock(),
            if (widget.status != null) ...[
              const SizedBox(height: 28),
              widget.status!,
            ],
            if (widget.sectionLabel != null) ...[
              const SizedBox(height: 28),
              Text(
                widget.sectionLabel!,
                style: const TextStyle(fontSize: 15, color: TvColors.muted),
              ),
            ],
            if (_count > 0) ...[
              const SizedBox(height: 28),
              _choices(),
            ],
            if (widget.footnote != null) ...[
              const SizedBox(height: 28),
              Text(
                widget.footnote!,
                style: const TextStyle(
                  fontSize: 13,
                  height: 1.4,
                  color: TvColors.faint,
                ),
              ),
            ],
          ],
        ),
      ),
    );
  }

  Widget _titleBlock() {
    return Column(
      key: ValueKey('${widget.swapKey}-title'),
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(
          widget.title,
          style: TextStyle(
            fontSize: widget.titleSize,
            height: widget.titleHeight,
            fontWeight: FontWeight.w500,
            color: TvColors.ink,
          ),
        ),
        if (widget.subtitle != null) ...[
          const SizedBox(height: 12),
          Text(
            widget.subtitle!,
            style: const TextStyle(
              fontSize: 16,
              height: 1.4,
              color: TvColors.muted,
            ),
          ),
        ],
      ],
    );
  }

  Widget _choices() {
    if (_keys.length != _count) {
      _keys = List.generate(_count, (_) => GlobalKey());
    }
    final children = <Widget>[
      for (var i = 0; i < widget.choices.length; i++)
        _ChoiceView(
          key: _keys[i],
          choice: widget.choices[i],
          focused: _focus == i,
          horizontal: widget.axis == Axis.horizontal,
          dense: widget.dense,
          onTap: () {
            _focusAt(i);
            final choice = widget.choices[i];
            if (choice.enabled && !choice.isField) choice.onActivate?.call();
          },
          onSubmitted: () => _move(1),
        ),
    ];
    if (widget.onBack != null) {
      children.add(
        _ChoiceView(
          key: _keys[widget.choices.length],
          choice: const TvChoice(label: 'Back'),
          focused: _focus == widget.choices.length,
          horizontal: false,
          dense: widget.dense,
          onTap: () {
            _focusAt(widget.choices.length);
            widget.onBack?.call();
          },
        ),
      );
    }
    if (widget.axis == Axis.horizontal) {
      final back =
          widget.onBack == null ? const <Widget>[] : [children.removeLast()];
      return Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          for (var i = 0; i < children.length; i++) ...[
            if (i > 0) const SizedBox(height: 8),
            children[i],
          ],
          ...back,
        ],
      );
    }
    final column = Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: children,
    );
    if (widget.choices.length <= 5) return column;
    // Full column width so the pill's shadow is not cut to the label width.
    // Hard clip so a scrolled row cannot paint over the title.
    return SizedBox(
      width: double.infinity,
      child: ConstrainedBox(
        constraints: const BoxConstraints(maxHeight: 420),
        child: SingleChildScrollView(
          controller: _scroll,
          clipBehavior: Clip.hardEdge,
          padding: const EdgeInsets.fromLTRB(40, 20, 56, 48),
          child: column,
        ),
      ),
    );
  }
}

class _ChoiceView extends StatelessWidget {
  const _ChoiceView({
    super.key,
    required this.choice,
    required this.focused,
    required this.horizontal,
    required this.dense,
    required this.onTap,
    this.onSubmitted,
  });

  final TvChoice choice;
  final bool focused;
  final bool horizontal;
  final bool dense;
  final VoidCallback onTap;
  final VoidCallback? onSubmitted;

  @override
  Widget build(BuildContext context) {
    final showPill = focused || (horizontal && !choice.isField);
    final label = _label(context);
    return Padding(
      padding: EdgeInsets.symmetric(
        horizontal: horizontal ? 0 : 4,
        vertical: horizontal ? 0 : (dense ? 2 : 8),
      ),
      child: Semantics(
        selected: focused,
        button: !choice.isField,
        enabled: choice.enabled,
        // Its own layer, the same size focused or not, and no scaling: moving
        // the focus fades one pill out and the next in, and repaints the two
        // of them only. A scaled pill blurred its text and shadow and redrew
        // the page every frame, and the swap from plain text to a pill moved
        // the label, which read as lag on a Pi 3.
        child: RepaintBoundary(
          child: MouseRegion(
            cursor: SystemMouseCursors.click,
            child: GestureDetector(
              onTap: choice.enabled ? onTap : null,
              child: _pill(label, shown: showPill),
            ),
          ),
        ),
      ),
    );
  }

  Widget _label(BuildContext context) {
    if (choice.isField) {
      return SizedBox(
        width: 280,
        child: TextField(
          controller: choice.controller,
          focusNode: choice.fieldFocus,
          style: const TextStyle(
            fontSize: 18,
            fontWeight: FontWeight.w500,
            color: TvColors.ink,
          ),
          cursorColor: TvColors.ink,
          decoration: InputDecoration(
            isCollapsed: true,
            border: InputBorder.none,
            hintText: choice.label,
            hintStyle: const TextStyle(color: TvColors.faint),
          ),
          textInputAction: TextInputAction.next,
          onSubmitted: (_) => onSubmitted?.call(),
        ),
      );
    }
    final text = choice.isField
        ? (choice.controller!.text.isEmpty
            ? choice.label
            : choice.controller!.text)
        : choice.label;
    final onGray = horizontal && !focused;
    // One size and weight, focused or not, so the label never shifts; only
    // its colour eases with the pill.
    // Merged into the inherited style: replacing it dropped the app's font
    // (Inter), and a Pi has no other, so the labels drew nothing.
    return AnimatedDefaultTextStyle(
      duration: TvMotion.focus,
      curve: TvMotion.curve,
      style: DefaultTextStyle.of(context).style.merge(TextStyle(
            fontSize: 17,
            fontWeight: FontWeight.w500,
            color: onGray
                ? Colors.white
                : (focused ? TvColors.ink : TvColors.muted),
          )),
      child: Text(text),
    );
  }

  Widget _pill(Widget child, {required bool shown}) {
    final gray = horizontal && !focused;
    final fill = gray ? TvColors.secondaryFill : Colors.white;
    return AnimatedContainer(
      duration: TvMotion.focus,
      curve: TvMotion.curve,
      constraints: BoxConstraints(minHeight: dense ? 44 : 48, minWidth: 180),
      padding: EdgeInsets.symmetric(horizontal: 28, vertical: dense ? 8 : 12),
      decoration: BoxDecoration(
        color: shown ? fill : fill.withValues(alpha: 0),
        borderRadius: BorderRadius.circular(28),
        boxShadow: [
          BoxShadow(
            color: shown ? const Color(0x14000000) : const Color(0x00000000),
            blurRadius: 22,
            spreadRadius: -6,
            offset: const Offset(0, 4),
          ),
        ],
      ),
      child: Align(alignment: Alignment.center, widthFactor: 1, child: child),
    );
  }
}

/// Large faint symbol used in place of the Nexiq mark.
class TvSideIcon extends StatelessWidget {
  const TvSideIcon(this.icon, {super.key});

  final IconData icon;

  @override
  Widget build(BuildContext context) {
    return Icon(icon, size: 220, color: const Color(0xFFD4D4D8));
  }
}

class _SettingsGear extends StatelessWidget {
  const _SettingsGear({required this.onPressed});

  final VoidCallback onPressed;

  @override
  Widget build(BuildContext context) {
    return Semantics(
      button: true,
      label: 'Settings',
      child: GestureDetector(
        behavior: HitTestBehavior.opaque,
        onTap: onPressed,
        child: const DecoratedBox(
          decoration: BoxDecoration(
            color: TvColors.pillSolid,
            shape: BoxShape.circle,
            boxShadow: [
              BoxShadow(
                  color: TvColors.shadow, blurRadius: 12, offset: Offset(0, 2)),
            ],
          ),
          child: SizedBox(
            width: 48,
            height: 48,
            child: Icon(Icons.settings, size: 18, color: TvColors.muted),
          ),
        ),
      ),
    );
  }
}

class _TvMark extends StatelessWidget {
  const _TvMark();

  @override
  Widget build(BuildContext context) {
    // The faint gray used on the TV canvas.
    return const NexiqBadge(size: 300, color: Color(0xFFD4D4D8));
  }
}

Widget tvStackTopLeft(Widget? current, List<Widget> previous) {
  return Stack(
    alignment: Alignment.topLeft,
    clipBehavior: Clip.hardEdge,
    children: [
      ...previous,
      if (current != null) current,
    ],
  );
}

/// The TV's light canvas, behind every page.
const tvCanvas = BoxDecoration(
  gradient: LinearGradient(
    begin: Alignment.topLeft,
    end: Alignment.bottomRight,
    colors: [TvColors.canvasTop, TvColors.canvasMid, TvColors.canvasBottom],
  ),
);

/// Changes between whole pages (Settings and the no-content page) with
/// [tvPageTransition], over the canvas: each page paints its own, and between
/// the leaving page fading out and the next fading in there is a moment with
/// neither, which flashed black on the TV with nothing behind them.
class TvPageSwitcher extends StatelessWidget {
  const TvPageSwitcher({super.key, required this.child});

  final Widget child;

  @override
  Widget build(BuildContext context) {
    return DecoratedBox(
      key: const Key('tv-canvas'),
      decoration: tvCanvas,
      child: SizedBox.expand(
        child: AnimatedSwitcher(
          duration: TvMotion.push,
          switchInCurve: Curves.linear,
          switchOutCurve: Curves.linear,
          layoutBuilder: tvStackTopLeft,
          transitionBuilder: tvPageTransition,
          child: child,
        ),
      ),
    );
  }
}

/// The leaving page fades out in the first half. The arriving page fades in
/// during the second half, so the two titles are never readable together.
Widget tvPageTransition(Widget child, Animation<double> animation) {
  final fade = CurvedAnimation(
    parent: animation,
    curve: const Interval(0.5, 1, curve: Curves.easeOut),
  );
  final slide = Tween<Offset>(
    begin: const Offset(16, 0),
    end: Offset.zero,
  ).animate(CurvedAnimation(
    parent: animation,
    curve: const Interval(0.5, 1, curve: Curves.easeOutCubic),
  ));
  return AnimatedBuilder(
    animation: animation,
    builder: (context, _) {
      return Opacity(
        opacity: fade.value.clamp(0.0, 1.0).toDouble(),
        child: Transform.translate(offset: slide.value, child: child),
      );
    },
  );
}

/// "Low power", in the same small dark pill as "Updating content", so a
/// sagging supply is visible over a playlist and over Settings.
class LowPowerPill extends StatelessWidget {
  const LowPowerPill({super.key});

  @override
  Widget build(BuildContext context) {
    return const IgnorePointer(
      child: DecoratedBox(
        decoration: BoxDecoration(
          color: Color(0xE61C1C1E),
          borderRadius: BorderRadius.all(Radius.circular(24)),
        ),
        child: Padding(
          padding: EdgeInsets.symmetric(horizontal: 18, vertical: 12),
          child: Row(mainAxisSize: MainAxisSize.min, children: [
            Icon(Icons.power_off, size: 18, color: Colors.white),
            SizedBox(width: 12),
            Text(
              'Low power',
              style: TextStyle(
                fontSize: 18,
                fontWeight: FontWeight.w500,
                color: Colors.white,
                decoration: TextDecoration.none,
              ),
            ),
          ]),
        ),
      ),
    );
  }
}

/// A thin bar for work in progress: filled to [value] when the box reports
/// how far it is, running on its own when it doesn't, so a long step never
/// looks hung. Its own layer: a running bar repaints every frame, and the
/// page around it mustn't (a Pi 3 can't keep a full 1080p page at 60 fps).
class TvActivityBar extends StatelessWidget {
  const TvActivityBar({super.key, this.value});

  final double? value;

  @override
  Widget build(BuildContext context) {
    return RepaintBoundary(
      child: SizedBox(
        width: 280,
        child: ClipRRect(
          borderRadius: BorderRadius.circular(4),
          child: LinearProgressIndicator(
            value: value,
            minHeight: 6,
            backgroundColor: const Color(0x14000000),
            color: TvColors.ink,
          ),
        ),
      ),
    );
  }
}
