Pod::Spec.new do |s|
 s.name = 'PortCore'
 s.version = '0.3.0'
 s.summary = 'port21 device integrations'
 s.description = 'Native storage, previews and security for port21.'
 s.author = 'port21'
 s.homepage = 'https://expo.dev/accounts/iret33/projects/port21'
 s.license = { :type => 'Proprietary' }
 s.source = { :path => '.' }
 s.platform = :ios, '16.4'
 s.swift_version = '5.9'
 s.static_framework = true
 s.dependency 'ExpoModulesCore'
 s.source_files = '*.swift'
 s.vendored_frameworks = 'Engine.xcframework'
 s.frameworks = 'Security', 'LocalAuthentication', 'QuickLook', 'PhotosUI', 'StoreKit', 'SystemConfiguration', 'CoreFoundation'
 s.pod_target_xcconfig = { 'DEFINES_MODULE' => 'YES' }
end
