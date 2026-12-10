// Draws the flasher's app icon on Apple's macOS icon grid: a rounded square inset in a 1024 canvas
// with a soft shadow, holding the NEXIQ mark (the light cookie with the N cut out).
//
//   swift scripts/make-icon.swift ../mobile/assets/images/logo-mark.png icon-source.png
//   npx tauri icon icon-source.png -o src-tauri/icons
import AppKit

let args = CommandLine.arguments
let mark = NSImage(contentsOfFile: args[1])!
let size = 1024.0
let body = NSRect(x: 100, y: 100, width: 824, height: 824)   // Apple's 824 pt body on the 1024 grid
let radius = 185.4                                         // ~22.5% of the body, as macOS app icons

let rep = NSBitmapImageRep(bitmapDataPlanes: nil, pixelsWide: Int(size), pixelsHigh: Int(size),
                           bitsPerSample: 8, samplesPerPixel: 4, hasAlpha: true, isPlanar: false,
                           colorSpaceName: .deviceRGB, bytesPerRow: 0, bitsPerPixel: 0)!
NSGraphicsContext.saveGraphicsState()
NSGraphicsContext.current = NSGraphicsContext(bitmapImageRep: rep)

let shape = NSBezierPath(roundedRect: body, xRadius: radius, yRadius: radius)
NSGraphicsContext.saveGraphicsState()
let shadow = NSShadow()
shadow.shadowColor = NSColor.black.withAlphaComponent(0.3)
shadow.shadowBlurRadius = 20
shadow.shadowOffset = NSSize(width: 0, height: -10)
shadow.set()
NSColor(srgbRed: 0x0f / 255, green: 0x0f / 255, blue: 0x0d / 255, alpha: 1).setFill()   // Lime ink
shape.fill()
NSGraphicsContext.restoreGraphicsState()

let markSize = 560.0
mark.draw(in: NSRect(x: (size - markSize) / 2, y: (size - markSize) / 2, width: markSize, height: markSize),
          from: .zero, operation: .sourceOver, fraction: 1)

NSGraphicsContext.restoreGraphicsState()
try! rep.representation(using: .png, properties: [:])!.write(to: URL(fileURLWithPath: args[2]))
