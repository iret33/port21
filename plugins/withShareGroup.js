// Opt in only after group registration and creation of the extension target.
const { withEntitlementsPlist, withInfoPlist } = require("expo/config-plugins");
module.exports = function withShareGroup(config) {
  const group = "group.app.port21.mobile";
  config = withInfoPlist(config, (c) => {
    c.modResults.PortShareGroup = group;
    return c;
  });
  return withEntitlementsPlist(config, (c) => {
    const field = "com.apple.security.application-groups";
    c.modResults[field] = [...new Set([...(c.modResults[field] || []), group])];
    return c;
  });
};
