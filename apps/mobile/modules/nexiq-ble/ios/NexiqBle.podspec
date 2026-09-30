Pod::Spec.new do |s|
  s.name           = 'NexiqBle'
  s.version        = '1.0.0'
  s.summary        = 'BLE screen setup: CoreBluetooth, AccessorySetupKit and nearby notifications'
  s.author         = 'NEXIQ'
  s.homepage       = 'https://nexiq.app'
  s.license        = 'UNLICENSED'
  s.platforms      = { :ios => '15.1' }
  s.source         = { git: '' }
  s.static_framework = true
  s.dependency 'ExpoModulesCore'
  s.frameworks     = 'CoreBluetooth', 'UserNotifications'
  # AccessorySetupKit exists from iOS 18: linked weakly, used behind #available.
  s.weak_frameworks = 'AccessorySetupKit'
  s.source_files   = '**/*.swift'
end
