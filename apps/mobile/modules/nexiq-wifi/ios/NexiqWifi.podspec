Pod::Spec.new do |s|
  s.name           = 'NexiqWifi'
  s.version        = '1.0.0'
  s.summary        = "Joins a NEXIQ screen's setup network (NEHotspotConfiguration)"
  s.author         = 'NEXIQ'
  s.homepage       = 'https://nexiq.app'
  s.license        = 'UNLICENSED'
  s.platforms      = { :ios => '15.1' }
  s.source         = { git: '' }
  s.static_framework = true
  s.dependency 'ExpoModulesCore'
  s.frameworks     = 'NetworkExtension'
  s.source_files   = '**/*.swift'
end
