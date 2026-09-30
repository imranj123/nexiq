Pod::Spec.new do |s|
  s.name           = 'NexiqScrollEdge'
  s.version        = '1.0.0'
  s.summary        = 'Links a SwiftUI list to the native navigation bar it scrolls under'
  s.author         = 'NEXIQ'
  s.homepage       = 'https://nexiq.app'
  s.license        = 'UNLICENSED'
  s.platforms      = { :ios => '15.1' }
  s.source         = { git: '' }
  s.static_framework = true
  s.dependency 'ExpoModulesCore'
  s.source_files   = '**/*.swift'
end
