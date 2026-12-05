import ExpoModulesCore
import ObjectiveC
import UIKit

/// Gives one tab the separate Liquid Glass bubble iOS 26 draws for a search tab
/// (News, Music), which react-native-screens cannot produce on its own.
///
/// react-native-screens builds its tab bar controller with the legacy
/// `viewControllers` API. iOS lifts a tab out of the bar only when it is a
/// `UISearchTab` in the `UITab` API, so this rebuilds the controller's tabs as
/// `UITab`s around the *same* view controllers — nothing is re-created, and the
/// screens keep owning their content.
///
/// Selection stays react-native-screens' job. Once tabs are in use UIKit calls
/// the tab-based delegate methods instead of the legacy ones, so those are
/// added to its controller class and forwarded to the legacy implementations it
/// already has: its navigation state, repeat-tap handling and JS events all run
/// exactly as before.
///
/// The bubble can also be an **action** rather than a tab, the way Mail's
/// compose button is: pressing it never selects its tab, and `onBubblePress`
/// fires instead, so the app can present a sheet over whatever tab is showing.
public class NexiqTabBubbleModule: Module {
  public func definition() -> ModuleDefinition {
    Name("NexiqTabBubble")
    Events("onBubblePress")

    OnCreate {
      TabBubbleAction.handler = { [weak self] in
        self?.sendEvent("onBubblePress", [:])
      }
    }

    AsyncFunction("promote") { (title: String, systemImage: String, action: Bool) -> Bool in
      TabBubbleAction.title = action ? title : nil
      guard #available(iOS 26.0, *) else { return false }
      return TabBubble.promote(title: title, systemImage: systemImage)
    }.runOnQueue(.main)
  }
}

/// Shared with the delegate block, which is installed once per class.
enum TabBubbleAction {
  static var handler: (() -> Void)?
  static var title: String?
  static var wrapped: Set<ObjectIdentifier> = []
  static var wrappedBars: Set<ObjectIdentifier> = []

  /// An action bubble's press: report it and keep the current tab.
  ///
  /// UIKit reports that press twice for a search-style tab (`shouldSelect`
  /// and `didSelect`), and each report used to present the setup sheet.
  /// One press, one event.
  @available(iOS 18.0, *)
  static func intercepts(_ tab: UITab) -> Bool {
    guard let title, tab.title == title else { return false }
    let now = ProcessInfo.processInfo.systemUptime
    if now - lastPress > 0.6 {
      lastPress = now
      DispatchQueue.main.async { handler?() }
    }
    return true
  }

  private static var lastPress: TimeInterval = 0
}

@available(iOS 26.0, *)
enum TabBubble {
  private static var observations: [ObjectIdentifier: NSKeyValueObservation] = [:]

  static func promote(title: String, systemImage: String) -> Bool {
    guard let controller = findTabBarController() else { return false }

    // Already promoted and still current.
    if controller.tabs.contains(where: { $0 is UISearchTab && $0.title == title }) {
      return true
    }

    guard let controllers = controller.viewControllers, !controllers.isEmpty,
          controllers.contains(where: { $0.tabBarItem.title == title }) else { return false }

    forwardTabDelegateCallbacks(of: controller)

    let selected = controller.selectedViewController
    let tabs: [UITab] = controllers.enumerated().map { index, child in
      let item = child.tabBarItem
      if item?.title == title {
        let tab = UISearchTab { _ in child }
        tab.title = title
        tab.image = UIImage(systemName: systemImage)
        // What makes iOS lift the tab out into its own bubble: a UISearchTab
        // alone stays in the bar. Keep activation enabled for the detached
        // shape; intercepts deduplicates the two delegate notifications.
        tab.automaticallyActivatesSearch = true
        return tab
      }
      return UITab(
        title: item?.title ?? "",
        image: item?.image,
        identifier: "nexiq-tab-\(index)"
      ) { _ in child }
    }
    controller.setTabs(tabs, animated: false)
    controller.tabBar.setNeedsLayout()
    if let selected, let tab = tabs.first(where: { $0.viewController === selected }) {
      controller.selectedTab = tab
    }

    // react-native-screens re-installs `viewControllers` when its children
    // change, which replaces these tabs; put the bubble back when it does.
    let key = ObjectIdentifier(controller)
    if observations[key] == nil {
      observations[key] = controller.observe(\.viewControllers, options: [.new]) { observed, _ in
        DispatchQueue.main.async {
          if !observed.tabs.contains(where: { $0 is UISearchTab }) {
            _ = promote(title: title, systemImage: systemImage)
          }
        }
      }
    }
    return true
  }

  /// The tab bar on screen now. A theme change remounts the navigator, and
  /// for a moment the outgoing tab bar is still in the tree beside the new
  /// one; promoting that one ("already done") left the new bar without its
  /// bubble. So only a controller whose view is in a window counts, and the
  /// last found — the newest — wins.
  private static func findTabBarController() -> UITabBarController? {
    var found: [UITabBarController] = []
    for scene in UIApplication.shared.connectedScenes {
      guard let windowScene = scene as? UIWindowScene else { continue }
      for window in windowScene.windows {
        collect(window.rootViewController, into: &found)
      }
    }
    return found.last { $0.viewIfLoaded?.window != nil }
  }

  private static func collect(_ root: UIViewController?, into found: inout [UITabBarController]) {
    guard let root else { return }
    if let tabs = root as? UITabBarController { found.append(tabs) }
    for child in root.children {
      collect(child, into: &found)
    }
    collect(root.presentedViewController, into: &found)
  }

  /// Adds the `UITab` delegate methods to the controller's delegate class,
  /// forwarding to its legacy view-controller methods. UIKit caches which
  /// delegate methods exist when the delegate is assigned, so it is re-assigned
  /// afterwards.
  private static func forwardTabDelegateCallbacks(of controller: UITabBarController) {
    guard let delegate = controller.delegate else { return }
    let cls: AnyClass = type(of: delegate)

    let legacyDid = NSSelectorFromString("tabBarController:didSelectViewController:")
    let shouldTab = NSSelectorFromString("tabBarController:shouldSelectTab:")
    let didTab = NSSelectorFromString("tabBarController:didSelectTab:previousTab:")

    // The action bubble's check runs first, whether the class already has
    // this method (it is then wrapped) or not (it is added, forwarding to the
    // legacy one).
    if !TabBubbleAction.wrapped.contains(ObjectIdentifier(cls)) {
      TabBubbleAction.wrapped.insert(ObjectIdentifier(cls))
      if let existing = class_getInstanceMethod(cls, shouldTab) {
        typealias Original = @convention(c) (AnyObject, Selector, UITabBarController, UITab) -> Bool
        let original = unsafeBitCast(method_getImplementation(existing), to: Original.self)
        let block: @convention(block) (AnyObject, UITabBarController, UITab) -> Bool = { target, bar, tab in
          if TabBubbleAction.intercepts(tab) { return false }
          return original(target, shouldTab, bar, tab)
        }
        method_setImplementation(existing, imp_implementationWithBlock(block))
      } else {
        let block: @convention(block) (AnyObject, UITabBarController, UITab) -> Bool = { target, bar, tab in
          if TabBubbleAction.intercepts(tab) { return false }
          guard let child = tab.viewController, let legacy = target as? UITabBarControllerDelegate else {
            return true
          }
          return legacy.tabBarController?(bar, shouldSelect: child) ?? true
        }
        class_addMethod(cls, shouldTab, imp_implementationWithBlock(block), "B@:@@@")
      }
    }

    if !class_respondsToSelector(cls, didTab), class_respondsToSelector(cls, legacyDid) {
      let block: @convention(block) (AnyObject, UITabBarController, UITab, UITab?) -> Void = { target, bar, tab, previous in
        // UIKit selects a search-style tab without asking first, so an action
        // bubble is caught here: go straight back, and never tell the
        // navigator it changed.
        if TabBubbleAction.intercepts(tab), let previous {
          bar.selectedTab = previous
          return
        }
        guard let child = tab.viewController else { return }
        (target as? UITabBarControllerDelegate)?.tabBarController?(bar, didSelect: child)
      }
      class_addMethod(cls, didTab, imp_implementationWithBlock(block), "v@:@@@@")
    }

    wrapTabBarSelection(of: controller)

    controller.delegate = nil
    controller.delegate = delegate
  }

  /// react-native-screens also hears the tap straight from the tab bar
  /// (`tabBar:didSelectItem:`) and switches tabs from there, whatever the
  /// delegate answered. For the action bubble that report is dropped.
  private static func wrapTabBarSelection(of controller: UITabBarController) {
    let cls: AnyClass = type(of: controller)
    let key = ObjectIdentifier(cls)
    let selector = NSSelectorFromString("tabBar:didSelectItem:")
    guard !TabBubbleAction.wrappedBars.contains(key), let existing = class_getInstanceMethod(cls, selector) else { return }
    TabBubbleAction.wrappedBars.insert(key)
    typealias Original = @convention(c) (AnyObject, Selector, UITabBar, UITabBarItem) -> Void
    let original = unsafeBitCast(method_getImplementation(existing), to: Original.self)
    let block: @convention(block) (AnyObject, UITabBar, UITabBarItem) -> Void = { target, bar, item in
      if let action = TabBubbleAction.title, item.title == action {
        return
      }
      original(target, selector, bar, item)
    }
    method_setImplementation(existing, imp_implementationWithBlock(block))
  }
}
