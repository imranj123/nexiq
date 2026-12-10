import ExpoModulesCore
import UIKit

/// Tells a screen's view controller which scroll view its content is.
///
/// UIKit drives the large title's collapse and the iOS 26 scroll-edge effect
/// from the view controller's *content scroll view*. react-native-screens only
/// registers React Native scroll views, so a SwiftUI `Form` scrolling inside an
/// `@expo/ui` `Host` goes unnoticed: the list slides under a large title that
/// never collapses. This view sits beside the `Host`, finds the scroll view
/// SwiftUI created, and registers it.
///
/// It also carries the screen's navigation-bar **subtitle** (iOS 26+), and its
/// **pull-to-refresh**. Both need this view's scroll view and controller, and
/// neither works any other way:
///
/// - react-native-screens exposes no option for the subtitle.
/// - SwiftUI's `refreshable` can't work here. With a large title, UIKit moves
///   the scroll view's `UIRefreshControl` into the navigation bar, the legacy
///   placement, while iOS 26 draws the large title inside the scroll view. The
///   control is left in a part of the bar that never shows, and it never
///   receives the pull, so neither the spinner nor the refresh happens. This
///   view watches the pull itself instead: a large activity indicator rides in
///   the gap under the bar as the list is pulled, and past the threshold it
///   fires `onRefresh` with a light haptic. While the screen reports
///   `refreshing`, the indicator stays in that gap, then fades.
public class NexiqScrollEdgeModule: Module {
  public func definition() -> ModuleDefinition {
    Name("NexiqScrollEdge")
    View(NexiqScrollEdgeView.self) {
      Events("onRefresh")
      Prop("subtitle") { (view: NexiqScrollEdgeView, subtitle: String?) in
        view.subtitle = subtitle
      }
      Prop("subtitleColor") { (view: NexiqScrollEdgeView, color: UIColor?) in
        view.subtitleColor = color
      }
      Prop("indicatorColor") { (view: NexiqScrollEdgeView, color: UIColor?) in
        view.indicatorColor = color
      }
      Prop("refreshEnabled") { (view: NexiqScrollEdgeView, enabled: Bool?) in
        view.refreshEnabled = enabled ?? false
      }
      Prop("refreshing") { (view: NexiqScrollEdgeView, refreshing: Bool?) in
        view.refreshing = refreshing ?? false
      }
    }
  }
}

final class NexiqScrollEdgeView: ExpoView {
  let onRefresh = EventDispatcher()

  private weak var linked: UIScrollView?
  private var offsetObservation: NSKeyValueObservation?
  private let spinner = UIActivityIndicatorView(style: .large)
  /// Set once a pull has fired, until the list settles back; one pull, one refresh.
  private var firedThisPull = false

  /// How far past the resting position a pull must go to refresh — the
  /// system control's distance.
  private static let refreshThreshold: CGFloat = 90

  var subtitle: String? {
    didSet { applySubtitle() }
  }

  /// The app's own secondary text colour. The system's grey, and even
  /// `.label`, resolve against the glass bar's adaptive appearance, which
  /// flips dark over a bright glow while the title keeps the app's colour.
  var subtitleColor: UIColor? {
    didSet { lastSubtitle = nil; applySubtitle() }
  }
  private var lastSubtitle: String?

  var indicatorColor: UIColor? {
    didSet { spinner.color = indicatorColor }
  }

  var refreshEnabled = false {
    didSet { if !refreshEnabled { spinner.alpha = 0 } }
  }

  var refreshing = false {
    didSet {
      guard refreshing != oldValue else { return }
      if refreshing {
        spinner.alpha = 1
        spinner.startAnimating()
      } else {
        UIView.animate(withDuration: 0.25, animations: { self.spinner.alpha = 0 }, completion: { _ in
          if !self.refreshing { self.spinner.stopAnimating() }
        })
      }
    }
  }

  required init(appContext: AppContext? = nil) {
    super.init(appContext: appContext)
    isUserInteractionEnabled = false
    spinner.hidesWhenStopped = false
    spinner.alpha = 0
    spinner.isUserInteractionEnabled = false
  }

  override func didMoveToWindow() {
    super.didMoveToWindow()
    link()
    applySubtitle()
    if window == nil { spinner.removeFromSuperview() }
  }

  override func layoutSubviews() {
    super.layoutSubviews()
    link()
  }

  private func applySubtitle() {
    guard #available(iOS 26.0, *), let controller = owningController() else { return }
    let current = controller.navigationItem.attributedSubtitle.map { String($0.characters) }
    guard current != subtitle || lastSubtitle != subtitle else { return }
    lastSubtitle = subtitle
    let styledSubtitle = subtitle.map { text in
      var styled = AttributedString(text)
      styled.uiKit.foregroundColor = subtitleColor ?? .secondaryLabel
      return styled
    }
    controller.navigationItem.attributedSubtitle = styledSubtitle
    // UIKit's large title falls back to the plain subtitle, dropping its
    // attributes. Set both so expanded and collapsed bars keep the same ink.
    controller.navigationItem.largeAttributedSubtitle = styledSubtitle
  }

  /// SwiftUI builds the list's scroll view lazily, after this view is in the
  /// window, so linking is retried on layout until it lands.
  private func link() {
    guard window != nil, let controller = owningController() else { return }
    guard let scrollView = firstScrollView(in: controller.view) else {
      DispatchQueue.main.async { [weak self] in self?.retry() }
      return
    }
    if linked === scrollView { return }
    linked = scrollView
    // Every edge, on every container up to the tab bar controller: the top edge
    // drives the large title, the bottom edge the tab bar's scroll-edge effect.
    //
    // Not a bug to chase: on a list only a little taller than the screen, the
    // minimised tab bar expands again when the list bounces at its end. That is
    // UIKit by design — it only keeps the bar minimised when content
    // "significantly exceeds the screen height" (Apple DTS,
    // developer.apple.com/forums/thread/809945) — and no public API changes it.
    var current: UIViewController? = controller
    while let each = current, !(each is UITabBarController) {
      each.setContentScrollView(scrollView, for: .all)
      current = each.parent
    }
    controller.navigationController?.navigationBar.setNeedsLayout()

    controller.view.addSubview(spinner)
    offsetObservation = scrollView.observe(\.contentOffset, options: [.new]) { [weak self] scrollView, _ in
      // KVO can arrive off the main actor's view of things; hop to keep UIKit happy.
      DispatchQueue.main.async { self?.track(scrollView) }
    }
  }

  /// Follows a pull: the spinner fades in with the distance, spins past the
  /// threshold, and the first crossing while the finger is down fires once.
  private func track(_ scrollView: UIScrollView) {
    guard refreshEnabled, let controller = owningController() else {
      spinner.alpha = 0
      return
    }
    let pulled = -(scrollView.contentOffset.y + scrollView.adjustedContentInset.top)

    let barBottom = controller.navigationController?.navigationBar.frame.maxY
      ?? (controller.view.window?.safeAreaInsets.top ?? 0) + 54
    // The gap that opens under the bar. While a load runs the list springs
    // back, so the indicator stays parked there instead of sliding into the glass.
    let travel = min(max(pulled, 0), 140)
    let y = refreshing ? barBottom + 36 : barBottom + travel * 0.55
    spinner.center = CGPoint(x: controller.view.bounds.midX, y: y)
    let scale = refreshing ? 1 : min(1, max(0.2, (pulled - 8) / 72))
    spinner.transform = CGAffineTransform(scaleX: scale, y: scale)
    controller.view.bringSubviewToFront(spinner)

    // Refreshing: the spinner stays until the screen is done.
    if refreshing { return }

    if pulled <= 0 {
      spinner.alpha = 0
      spinner.stopAnimating()
      if !scrollView.isTracking { firedThisPull = false }
      return
    }

    // Only a finger's pull shows it: the list also sits past its top for a
    // moment while it lays out at launch, which isn't a pull.
    guard scrollView.isTracking || firedThisPull else {
      spinner.alpha = 0
      return
    }
    spinner.alpha = min(1, max(0, (pulled - 12) / 48))
    if pulled >= Self.refreshThreshold {
      if !spinner.isAnimating { spinner.startAnimating() }
      if scrollView.isTracking && !firedThisPull {
        firedThisPull = true
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        onRefresh([:])
      }
    } else if !firedThisPull {
      spinner.stopAnimating()
    }
  }

  private var attempts = 0
  private func retry() {
    guard linked == nil, attempts < 20 else { return }
    attempts += 1
    link()
  }

  /// The nearest view controller — the react-native-screens screen, since this
  /// view is a direct child of the screen's content, outside the `Host`.
  private func owningController() -> UIViewController? {
    var responder: UIResponder? = self
    while let next = responder?.next {
      if let controller = next as? UIViewController { return controller }
      responder = next
    }
    return nil
  }

  /// Breadth-first, so the screen's own list wins over any scroll view nested
  /// inside one of its rows.
  private func firstScrollView(in root: UIView) -> UIScrollView? {
    var queue: [UIView] = [root]
    while !queue.isEmpty {
      let view = queue.removeFirst()
      if let scrollView = view as? UIScrollView, view !== root, scrollView.isScrollEnabled,
         scrollView.bounds.height > 0 {
        return scrollView
      }
      queue.append(contentsOf: view.subviews)
    }
    return nil
  }
}
