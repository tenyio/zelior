// Exact paths only. Other files in these directories are ordinary attachments.
export const accountPagePattern =
  "(?:console|uc|uc/(?:notifications|devices|messages)|console/(?:attachments|s3-associations|site-menus|theme|icons|users|roles|system-settings|parameters|dict-types|operation-logs|login-logs|monitor|jobs|open-applications))"
export const accountPage = new RegExp("^/" + accountPagePattern + "$")
