Pod::Spec.new do |s|
  s.name           = 'NexiqTabBubble'
  s.version        = '1.0.0'
  s.summary        = "Lifts one native tab into iOS 26's separate Liquid Glass bubble"
  s.author         = 'NEXIQ'
  s.homepage       = 'https://nexiq.app'
  s.license        = 'UNLICENSED'
  s.platforms      = { :ios => '15.1' }
  s.source         = { git: '' }
  s.static_framework = true
  s.dependency 'ExpoModulesCore'
  s.source_files   = '**/*.swift'
end
