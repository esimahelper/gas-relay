const EXTERNAL_RELAY_URL = "http://{ip/domain}:{port}/{path}";

function doPost(e) {
    try {
        var options = {
            'method': 'post',
            'contentType': 'application/json',
            'payload': e.postData.contents,
            'muteHttpExceptions': true
        };
        var response = UrlFetchApp.fetch(EXTERNAL_RELAY_URL, options);
        return ContentService.createTextOutput(response.getContentText()).setMimeType(ContentService.MimeType.JSON);                     
    } catch(err) {
        return ContentService.createTextOutput(JSON.stringify({ s: 500, e: "Google to EXTERNAL RELAY Failed: " + String(err) })).setMimeType(ContentService.MimeType.JSON);
    }
}

function doGet(e) {
  return HtmlService.createHtmlOutput("<h1>Google to EXTERNAL RELAY Relay is Active</h1>");
}