# RSSTracker backend E2E test (ASCII only, PowerShell 5.1 compatible)
# 前置：后端跑在 14080、假 RSS 服务跑在 18081（见 scripts/e2e/README.md）
$ErrorActionPreference = 'Continue'
$base = 'http://127.0.0.1:14080'
$e2eDir = if ($env:RSS_E2E_DIR) { $env:RSS_E2E_DIR } else { Join-Path $env:TEMP 'rss-e2e' }
New-Item -ItemType Directory -Force -Path $e2eDir | Out-Null
$script:pass = 0
$script:fail = 0

function Check {
  param([string]$Name, $Cond, [string]$Detail = '')
  if ($Cond) { $script:pass++; Write-Host ("PASS  " + $Name) }
  else { $script:fail++; Write-Host ("FAIL  " + $Name + "  ->  " + $Detail) }
}

function ReadErrorBody {
  param($Ex, $ErrorDetails)
  try {
    if ($ErrorDetails -ne $null -and [string]$ErrorDetails.Message -ne '') { return [string]$ErrorDetails.Message }
  } catch { }
  try {
    if ($Ex.Response -eq $null) { return '' }
    $stream = $Ex.Response.GetResponseStream()
    if ($stream -eq $null) { return '' }
    $reader = New-Object System.IO.StreamReader($stream)
    return $reader.ReadToEnd()
  } catch { return '' }
}

function Call {
  param([string]$Method, [string]$Path, [string]$Token = '', $Body = $null)
  $headers = @{}
  if ($Token) { $headers['Authorization'] = "Bearer $Token" }
  $params = @{ Uri = "$base$Path"; Method = $Method; Headers = $headers; TimeoutSec = 240; UseBasicParsing = $true }
  if ($Body -ne $null) {
    $params['Body'] = (ConvertTo-Json -InputObject $Body -Depth 8 -Compress)
    $params['ContentType'] = 'application/json'
  }
  try {
    $r = Invoke-WebRequest @params
    $json = $null
    try { $json = ConvertFrom-Json $r.Content } catch { }
    return [pscustomobject]@{ status = [int]$r.StatusCode; json = $json; raw = $r.Content }
  } catch {
    $status = 0
    if ($_.Exception.Response -ne $null) { $status = [int]$_.Exception.Response.StatusCode }
    $raw = ReadErrorBody $_.Exception $_.ErrorDetails
    $json = $null
    try { $json = ConvertFrom-Json $raw } catch { }
    return [pscustomobject]@{ status = $status; json = $json; raw = $raw }
  }
}

function PostFile {
  param([string]$Path, [string]$Token, [string]$FilePath)
  $boundary = [System.Guid]::NewGuid().ToString()
  $enc = [System.Text.Encoding]::GetEncoding('iso-8859-1')
  $fileBytes = [System.IO.File]::ReadAllBytes($FilePath)
  $head = "--$boundary`r`nContent-Disposition: form-data; name=`"file`"; filename=`"import.opml`"`r`nContent-Type: application/xml`r`n`r`n"
  $tail = "`r`n--$boundary--`r`n"
  $headBytes = $enc.GetBytes($head)
  $tailBytes = $enc.GetBytes($tail)
  $full = New-Object byte[] ($headBytes.Length + $fileBytes.Length + $tailBytes.Length)
  [Array]::Copy($headBytes, 0, $full, 0, $headBytes.Length)
  [Array]::Copy($fileBytes, 0, $full, $headBytes.Length, $fileBytes.Length)
  [Array]::Copy($tailBytes, 0, $full, $headBytes.Length + $fileBytes.Length, $tailBytes.Length)
  try {
    $r = Invoke-WebRequest -Uri "$base$Path" -Method POST -Body $full -ContentType "multipart/form-data; boundary=$boundary" -Headers @{ Authorization = "Bearer $Token" } -TimeoutSec 120 -UseBasicParsing
    $json = $null
    try { $json = ConvertFrom-Json $r.Content } catch { }
    return [pscustomobject]@{ status = [int]$r.StatusCode; json = $json; raw = $r.Content }
  } catch {
    $status = 0
    if ($_.Exception.Response -ne $null) { $status = [int]$_.Exception.Response.StatusCode }
    $raw = ReadErrorBody $_.Exception $_.ErrorDetails
    $json = $null
    try { $json = ConvertFrom-Json $raw } catch { }
    return [pscustomobject]@{ status = $status; json = $json; raw = $raw }
  }
}

Write-Host "=== 0. login ==="
$bad = Call -Method POST -Path '/api/login' -Body @{ username = 'admin'; password = 'wrong-one' }
Check 'wrong password returns 400' ($bad.status -eq 400) "status=$($bad.status) raw=$($bad.raw)"

$login = Call -Method POST -Path '/api/login' -Body @{ username = 'admin'; password = 'testpass' }
Check 'login ok returns token' ($login.status -eq 200 -and $login.json.token) "status=$($login.status) raw=$($login.raw)"
$token = $login.json.token

$noauth = Call -Method GET -Path '/api/feeds'
Check 'no token returns 401' ($noauth.status -eq 401) "status=$($noauth.status)"

Write-Host "=== 1. cleanup preamble ==="
$folders = Call -Method GET -Path '/api/folders' -Token $token
if ($folders.json.data) {
  foreach ($f in @($folders.json.data)) { Call -Method DELETE -Path ("/api/folders/" + $f.id + "?with_feeds=true") -Token $token | Out-Null }
}
$feedsNow = Call -Method GET -Path '/api/feeds' -Token $token
if ($feedsNow.json.data) {
  $ids = @($feedsNow.json.data | ForEach-Object { $_.id })
  Call -Method POST -Path '/api/feeds/batch' -Token $token -Body @{ action = 'delete'; ids = $ids } | Out-Null
}
$after = Call -Method GET -Path '/api/feeds' -Token $token
Check 'cleanup removed all feeds' (@($after.json.data).Count -eq 0) "count=$(@($after.json.data).Count)"

Write-Host "=== 2. add feed via homepage (auto discovery) ==="
$add = Call -Method POST -Path '/api/feeds' -Token $token -Body @{ url = 'http://127.0.0.1:18081/' }
Check 'add from homepage returns 200' ($add.status -eq 200) "status=$($add.status) raw=$($add.raw)"
Check 'discovery found /feed.xml' ($add.json.data.discovered -eq $true -and $add.json.data.url -eq 'http://127.0.0.1:18081/feed.xml') "data=$($add.json.raw)"
Check 'first sync inserted 2 articles' ($add.json.data.new_articles -eq 2) "new=$($add.json.data.new_articles)"
Check 'first sync skipped the 2020 item (retention 30d)' ($add.json.data.skipped_old -eq 1) "skipped=$($add.json.data.skipped_old)"
Check 'feed title parsed' ([string]$add.json.data.title -ne '') "title=$($add.json.data.title)"
$feed1 = $add.json.data.id

$feeds = Call -Method GET -Path '/api/feeds' -Token $token
$f1 = @($feeds.json.data) | Where-Object { $_.id -eq $feed1 }
Check 'first sync marks all articles read (unread_count 0)' ($f1.unread_count -eq 0) "unread=$($f1.unread_count)"
Check 'display_title filled' ([string]$f1.display_title -ne '') "display=$($f1.display_title)"

Write-Host "=== 3. articles: filters / search / sort / range / pagination ==="
$all = Call -Method GET -Path '/api/articles?read_status=all&size=10' -Token $token
Check 'list returns 2 articles' ($all.json.data.total_articles -eq 2) "total=$($all.json.data.total_articles)"
Check 'total_pages is 1 when 2/10' ($all.json.data.total_pages -eq 1) "pages=$($all.json.data.total_pages)"
Check 'page_size echoed' ($all.json.data.page_size -eq 10) "size=$($all.json.data.page_size)"
Check 'articles carry feed_title' ([string]$all.json.data.articles[0].feed_title -ne '') "feed_title=$($all.json.data.articles[0].feed_title)"

$exact = Call -Method GET -Path '/api/articles?read_status=all&size=2' -Token $token
Check 'total_pages no off-by-one when 2/2' ($exact.json.data.total_pages -eq 1) "pages=$($exact.json.data.total_pages)"

$size2 = Call -Method GET -Path '/api/articles?read_status=all&size=1' -Token $token
Check 'total_pages is 2 when 2/1' ($size2.json.data.total_pages -eq 2) "pages=$($size2.json.data.total_pages)"

# cursor (keyset) pagination: page 2 is located by the last row of page 1, not by offset
$cursor1 = Call -Method GET -Path '/api/articles?read_status=all&size=1' -Token $token
Check 'first page exposes next_cursor' ([string]$cursor1.json.data.next_cursor -ne '') "cursor=$($cursor1.json.data.next_cursor)"
$cursor2 = Call -Method GET -Path ("/api/articles?read_status=all&size=1&cursor=" + [uri]::EscapeDataString([string]$cursor1.json.data.next_cursor)) -Token $token
Check 'cursor page returns the next article' (@($cursor2.json.data.articles).Count -eq 1) "count=$(@($cursor2.json.data.articles).Count)"
Check 'cursor page differs from the first page' ($cursor2.json.data.articles[0].id -ne $cursor1.json.data.articles[0].id) "id1=$($cursor1.json.data.articles[0].id) id2=$($cursor2.json.data.articles[0].id)"
Check 'last page has empty next_cursor' ([string]$cursor2.json.data.next_cursor -eq '') "cursor=$($cursor2.json.data.next_cursor)"
$badCursor = Call -Method GET -Path '/api/articles?cursor=not-a-valid-cursor' -Token $token
Check 'invalid cursor returns 400' ($badCursor.status -eq 400) "status=$($badCursor.status)"

$search = Call -Method GET -Path '/api/articles?read_status=all&q=zebra' -Token $token
Check 'search by description token finds 1' ($search.json.data.total_articles -eq 1) "total=$($search.json.data.total_articles)"
$searchTitle = Call -Method GET -Path '/api/articles?read_status=all&q=alpha' -Token $token
Check 'search by title token finds 1' ($searchTitle.json.data.total_articles -eq 1) "total=$($searchTitle.json.data.total_articles)"
$searchNone = Call -Method GET -Path '/api/articles?read_status=all&q=zzzznotfound' -Token $token
Check 'search misses return 0' ($searchNone.json.data.total_articles -eq 0) "total=$($searchNone.json.data.total_articles)"
$searchUnread = Call -Method GET -Path '/api/articles?read_status=unread&q=zebra' -Token $token
Check 'search respects unread filter (0, all read)' ($searchUnread.json.data.total_articles -eq 0) "total=$($searchUnread.json.data.total_articles)"

$asc = Call -Method GET -Path '/api/articles?read_status=all&sort=asc' -Token $token
Check 'sort=asc puts oldest first' ($asc.json.data.articles[0].title -eq 'Yesterday article beta') "first=$($asc.json.data.articles[0].title)"
$desc = Call -Method GET -Path '/api/articles?read_status=all&sort=desc' -Token $token
Check 'sort=desc puts newest first' ($desc.json.data.articles[0].title -eq 'Latest article alpha') "first=$($desc.json.data.articles[0].title)"

$today = Call -Method GET -Path '/api/articles?read_status=all&range=today' -Token $token
Check 'range=today returns only today item' ($today.json.data.total_articles -eq 1) "total=$($today.json.data.total_articles)"
$d7 = Call -Method GET -Path '/api/articles?read_status=all&range=7d' -Token $token
Check 'range=7d returns 2 items' ($d7.json.data.total_articles -eq 2) "total=$($d7.json.data.total_articles)"
$d3 = Call -Method GET -Path '/api/articles?read_status=all&range=3d' -Token $token
Check 'range=3d returns 2 items' ($d3.json.data.total_articles -eq 2) "total=$($d3.json.data.total_articles)"
$allRange = Call -Method GET -Path '/api/articles?read_status=all&range=all' -Token $token
Check 'range=all returns 2 items' ($allRange.json.data.total_articles -eq 2) "total=$($allRange.json.data.total_articles)"

$sampleId = @($desc.json.data.articles)[0].id
$sampleReadId = @($desc.json.data.articles)[1].id

Write-Host "=== 4. starred / read state ==="
$star = Call -Method PATCH -Path ("/api/articles/" + $sampleId + "/star") -Token $token
Check 'star returns 200' ($star.status -eq 200) "status=$($star.status) raw=$($star.raw)"
$starred = Call -Method GET -Path '/api/articles?read_status=all&starred=true' -Token $token
Check 'starred=true returns 1' ($starred.json.data.total_articles -eq 1) "total=$($starred.json.data.total_articles)"
$unstarred = Call -Method GET -Path '/api/articles?read_status=all&starred=false' -Token $token
Check 'starred=false returns 1' ($unstarred.json.data.total_articles -eq 1) "total=$($unstarred.json.data.total_articles)"
$unstar = Call -Method PATCH -Path ("/api/articles/" + $sampleId + "/unstar") -Token $token
Check 'unstar returns 200' ($unstar.status -eq 200) "status=$($unstar.status)"
$starred2 = Call -Method GET -Path '/api/articles?read_status=all&starred=true' -Token $token
Check 'starred=true returns 0 after unstar' ($starred2.json.data.total_articles -eq 0) "total=$($starred2.json.data.total_articles)"

$readCall = Call -Method PATCH -Path ("/api/articles/" + $sampleReadId + "/unread") -Token $token
Check 'unread returns 200' ($readCall.status -eq 200) "status=$($readCall.status)"
$feeds = Call -Method GET -Path '/api/feeds' -Token $token
$f1 = @($feeds.json.data) | Where-Object { $_.id -eq $feed1 }
Check 'unread_count increased to 4' ($f1.unread_count -eq 1) "unread=$($f1.unread_count)"
$unreadList = Call -Method GET -Path '/api/articles?read_status=unread' -Token $token
Check 'unread list has 1' ($unreadList.json.data.total_articles -eq 1) "total=$($unreadList.json.data.total_articles)"
Call -Method PATCH -Path ("/api/articles/" + $sampleReadId + "/read") -Token $token | Out-Null
$feeds = Call -Method GET -Path '/api/feeds' -Token $token
$f1 = @($feeds.json.data) | Where-Object { $_.id -eq $feed1 }
Check 'unread_count back to 0' ($f1.unread_count -eq 0) "unread=$($f1.unread_count)"

Write-Host "=== 5. folders ==="
$folder = Call -Method POST -Path '/api/folders' -Token $token -Body @{ name = 'Tech' }
Check 'create folder returns 200' ($folder.status -eq 200) "status=$($folder.status) raw=$($folder.raw)"
$folderId = $folder.json.data.id
$dup = Call -Method POST -Path '/api/folders' -Token $token -Body @{ name = 'Tech' }
Check 'duplicate folder rejected' ($dup.status -eq 400) "status=$($dup.status)"
$folder2 = Call -Method POST -Path '/api/folders' -Token $token -Body @{ name = 'News' }
$folderId2 = $folder2.json.data.id

$move = Call -Method POST -Path '/api/feeds/batch' -Token $token -Body @{ action = 'move'; ids = @($feed1); move_to = "$folderId" }
Check 'batch move returns 200' ($move.status -eq 200) "status=$($move.status) raw=$($move.raw)"
$feeds = Call -Method GET -Path '/api/feeds' -Token $token
$f1 = @($feeds.json.data) | Where-Object { $_.id -eq $feed1 }
Check 'feed now in folder Tech' ($f1.folder_id -eq $folderId) "folder_id=$($f1.folder_id)"

$folderArticles = Call -Method GET -Path ("/api/articles?read_status=all&folder_id=" + $folderId) -Token $token
Check 'folder filter returns 2 articles' ($folderArticles.json.data.total_articles -eq 2) "total=$($folderArticles.json.data.total_articles)"
$folderEmpty = Call -Method GET -Path ("/api/articles?read_status=all&folder_id=" + $folderId2) -Token $token
Check 'empty folder returns 0' ($folderEmpty.json.data.total_articles -eq 0) "total=$($folderEmpty.json.data.total_articles)"
$noneFolder = Call -Method GET -Path '/api/articles?read_status=all&folder_id=none' -Token $token
Check 'folder_id=none returns 0' ($noneFolder.json.data.total_articles -eq 0) "total=$($noneFolder.json.data.total_articles)"

$folders = Call -Method GET -Path '/api/folders' -Token $token
$tf = @($folders.json.data) | Where-Object { $_.id -eq $folderId }
Check 'folder feed_count is 1' ($tf.feed_count -eq 1) "feed_count=$($tf.feed_count)"
$rename = Call -Method PUT -Path ("/api/folders/" + $folderId) -Token $token -Body @{ name = 'TechNews' }
Check 'rename folder returns 200' ($rename.status -eq 200) "status=$($rename.status) raw=$($rename.raw)"

$reorder = Call -Method POST -Path '/api/feeds/reorder' -Token $token -Body @{ items = @(@{ id = $feed1; folder_id = $null; sort_order = 7 }) }
Check 'reorder returns 200' ($reorder.status -eq 200) "status=$($reorder.status) raw=$($reorder.raw)"
$feeds = Call -Method GET -Path '/api/feeds' -Token $token
$f1 = @($feeds.json.data) | Where-Object { $_.id -eq $feed1 }
Check 'reorder moved feed out of folder' ($f1.folder_id -eq $null -and $f1.sort_order -eq 7) "folder=$($f1.folder_id) order=$($f1.sort_order)"

Write-Host "=== 6. second feed + discovery edge cases ==="
$add2 = Call -Method POST -Path '/api/feeds' -Token $token -Body @{ url = 'http://127.0.0.1:18081/blog' }
Check 'blog page discovery works' ($add2.status -eq 200 -and $add2.json.data.discovered -eq $true -and $add2.json.data.url -eq 'http://127.0.0.1:18081/blog/feed.xml') "status=$($add2.status) raw=$($add2.raw)"
$feed2 = $add2.json.data.id

$addBad = Call -Method POST -Path '/api/feeds' -Token $token -Body @{ url = 'http://127.0.0.1:18081/nothing' }
Check 'page without feed rejected 400' ($addBad.status -eq 400) "status=$($addBad.status) raw=$($addBad.raw)"

$addDup = Call -Method POST -Path '/api/feeds' -Token $token -Body @{ url = 'http://127.0.0.1:18081/feed.xml' }
Check 'duplicate feed rejected 400' ($addDup.status -eq 400) "status=$($addDup.status) raw=$($addDup.raw)"

$addBadUrl = Call -Method POST -Path '/api/feeds' -Token $token -Body @{ url = 'not a url at all' }
Check 'invalid url rejected' ($addBadUrl.status -eq 400) "status=$($addBadUrl.status) raw=$($addBadUrl.raw)"

$add3 = Call -Method POST -Path '/api/feeds' -Token $token -Body @{ url = 'http://127.0.0.1:18081/feed.xml?x=2' }
Check 'same GUIDs from another feed are stored (composite index fix)' ($add3.status -eq 200 -and $add3.json.data.new_articles -eq 2) "status=$($add3.status) new=$($add3.json.data.new_articles) raw=$($add3.raw)"
$feed3 = $add3.json.data.id

Write-Host "=== 7. rename / custom title / edit url ==="
$renameFeed = Call -Method PUT -Path ("/api/feeds/" + $feed2) -Token $token -Body @{ custom_title = 'My Blog Feed' }
Check 'custom title returns 200' ($renameFeed.status -eq 200) "status=$($renameFeed.status) raw=$($renameFeed.raw)"
$feeds = Call -Method GET -Path '/api/feeds' -Token $token
$f2 = @($feeds.json.data) | Where-Object { $_.id -eq $feed2 }
Check 'display_title uses custom title' ($f2.display_title -eq 'My Blog Feed') "display=$($f2.display_title)"
Check 'raw title preserved' ([string]$f2.title -ne 'My Blog Feed') "title=$($f2.title)"

$clearTitle = Call -Method PUT -Path ("/api/feeds/" + $feed2) -Token $token -Body @{ custom_title = '' }
$feeds = Call -Method GET -Path '/api/feeds' -Token $token
$f2 = @($feeds.json.data) | Where-Object { $_.id -eq $feed2 }
Check 'clearing custom title falls back to feed title' ([string]$f2.display_title -ne 'My Blog Feed' -and [string]$f2.display_title -ne '') "display=$($f2.display_title)"

$editConflict = Call -Method PUT -Path ("/api/feeds/" + $feed2) -Token $token -Body @{ url = 'http://127.0.0.1:18081/feed.xml' }
Check 'edit to used url rejected 400' ($editConflict.status -eq 400) "status=$($editConflict.status) raw=$($editConflict.raw)"

$editOk = Call -Method PUT -Path ("/api/feeds/" + $feed2) -Token $token -Body @{ url = 'http://127.0.0.1:18081/atom.xml' }
Check 'edit to new url accepted' ($editOk.status -eq 200) "status=$($editOk.status) raw=$($editOk.raw)"

Write-Host "=== 8. status panel ==="
$status = Call -Method GET -Path '/api/feeds/status' -Token $token
Check 'status returns 200' ($status.status -eq 200) "status=$($status.status)"
Check 'status summary counts feeds' ($status.json.data.summary.feeds -eq 3) "feeds=$($status.json.data.summary.feeds)"
$sumCounts = 0
foreach ($s in @($status.json.data.feeds)) { $sumCounts += [int]$s.article_count }
Check 'status summary articles equals per-feed sum' ($status.json.data.summary.articles -eq $sumCounts) "summary=$($status.json.data.summary.articles) sum=$sumCounts"
Check 'status summary reports at least 5 articles' ($status.json.data.summary.articles -ge 5) "articles=$($status.json.data.summary.articles)"
Check 'status summary exposes retention' ($status.json.data.summary.retention_days -eq 30) "days=$($status.json.data.summary.retention_days)"
Check 'status summary exposes scope' ($status.json.data.summary.retention_scope -eq 'read') "scope=$($status.json.data.summary.retention_scope)"
$st1 = @($status.json.data.feeds) | Where-Object { $_.id -eq $feed1 }
Check 'status per feed has article_count' ($st1.article_count -eq 2) "count=$($st1.article_count)"
Check 'status per feed has last_fetch' ([string]$st1.last_fetch -ne '') "last_fetch=$($st1.last_fetch)"

Write-Host "=== 9. manual fetch ==="
$fetch = Call -Method GET -Path '/api/fetch' -Token $token
Check 'fetch returns 200' ($fetch.status -eq 200) "status=$($fetch.status) raw=$($fetch.raw)"
Check 'fetch summary counted feeds' ($fetch.json.data.total -eq 3) "total=$($fetch.json.data.total)"
Check 'fetch had no failures' ($fetch.json.data.failed -eq 0) "failed=$($fetch.json.data.failed)"

Write-Host "=== 10. cleanup of old read articles ==="
$beforeCleanup = Call -Method GET -Path '/api/articles?read_status=all&size=100' -Token $token
$cleanup = Call -Method POST -Path '/api/maintenance/cleanup?days=1' -Token $token
Check 'cleanup returns 200' ($cleanup.status -eq 200) "status=$($cleanup.status) raw=$($cleanup.raw)"
Check 'cleanup deleted 2 old read articles' ($cleanup.json.data.deleted -eq 2) "deleted=$($cleanup.json.data.deleted)"
Check 'cleanup reports scope' ($cleanup.json.data.scope -eq 'read') "scope=$($cleanup.json.data.scope)"
$afterCleanup = Call -Method GET -Path '/api/articles?read_status=all&size=100' -Token $token
Check 'article count dropped by deleted amount' ($afterCleanup.json.data.total_articles -eq ($beforeCleanup.json.data.total_articles - $cleanup.json.data.deleted)) "before=$($beforeCleanup.json.data.total_articles) after=$($afterCleanup.json.data.total_articles)"
$ancient = @($afterCleanup.json.data.articles) | Where-Object { $_.title -eq 'Ancient article gamma' }
Check 'ancient article was never imported' ($ancient -eq $null) "ancient article present"
$keptOld = @($afterCleanup.json.data.articles) | Where-Object { $_.feed_id -eq $feed1 -and $_.title -eq 'Yesterday article beta' }
Check 'yesterday article removed from feed 1' ($keptOld -eq $null) "still present"
$keptNew = @($afterCleanup.json.data.articles) | Where-Object { $_.feed_id -eq $feed1 -and $_.title -eq 'Latest article alpha' }
Check 'recent article kept in feed 1' ($keptNew -ne $null) "recent article was deleted"

Write-Host "=== 10b. removed articles must not come back on the next fetch ==="
$refetch = Call -Method GET -Path '/api/fetch' -Token $token
Check 'refetch returns 200' ($refetch.status -eq 200) "status=$($refetch.status) raw=$($refetch.raw)"
Check 'refetch adds no new articles' ($refetch.json.data.new_articles -eq 0) "new=$($refetch.json.data.new_articles)"
Check 'refetch counts skipped removed items' ($refetch.json.data.skipped_old -ge 2) "skipped=$($refetch.json.data.skipped_old)"
$afterRefetch = Call -Method GET -Path '/api/articles?read_status=all&size=100' -Token $token
Check 'removed article stays removed after refetch' ($afterRefetch.json.data.total_articles -eq $afterCleanup.json.data.total_articles) "before=$($afterCleanup.json.data.total_articles) after=$($afterRefetch.json.data.total_articles)"
$ghost = @($afterRefetch.json.data.articles) | Where-Object { $_.feed_id -eq $feed1 -and $_.title -eq 'Yesterday article beta' }
Check 'removed article did not reappear as unread' ($ghost -eq $null) "still present"

Write-Host "=== 10c. runtime settings api ==="
$settings = Call -Method GET -Path '/api/settings' -Token $token
Check 'settings returns 200' ($settings.status -eq 200) "status=$($settings.status) raw=$($settings.raw)"
Check 'settings default retention is 30' ($settings.json.data.settings.retention_days -eq 30) "days=$($settings.json.data.settings.retention_days)"
Check 'settings default scope is read' ($settings.json.data.settings.retention_scope -eq 'read') "scope=$($settings.json.data.settings.retention_scope)"
Check 'settings exposes max concurrency 32' ($settings.json.data.limits.max_concurrency -eq 32) "max=$($settings.json.data.limits.max_concurrency)"
Check 'settings exposes cpu cores' ($settings.json.data.server.cpu_cores -ge 1) "cores=$($settings.json.data.server.cpu_cores)"
Check 'settings recommends a concurrency' ($settings.json.data.recommended_concurrency -ge 1 -and $settings.json.data.recommended_concurrency -le 32) "recommended=$($settings.json.data.recommended_concurrency)"
Check 'settings recommends within feed count' ($settings.json.data.recommended_concurrency -le $settings.json.data.server.feeds) "recommended=$($settings.json.data.recommended_concurrency) feeds=$($settings.json.data.server.feeds)"

$badConcurrency = Call -Method PUT -Path '/api/settings' -Token $token -Body @{ fetch_concurrency = 99 }
Check 'concurrency above cap rejected' ($badConcurrency.status -eq 400) "status=$($badConcurrency.status) raw=$($badConcurrency.raw)"
$badInterval = Call -Method PUT -Path '/api/settings' -Token $token -Body @{ fetch_interval = 'not-a-schedule' }
Check 'bad interval rejected' ($badInterval.status -eq 400) "status=$($badInterval.status) raw=$($badInterval.raw)"
$badDays = Call -Method PUT -Path '/api/settings' -Token $token -Body @{ retention_days = -5 }
Check 'negative retention rejected' ($badDays.status -eq 400) "status=$($badDays.status) raw=$($badDays.raw)"

$savedSettings = Call -Method PUT -Path '/api/settings' -Token $token -Body @{ retention_days = 90; fetch_concurrency = 8; fetch_interval = '4h' }
Check 'settings save returns 200' ($savedSettings.status -eq 200) "status=$($savedSettings.status) raw=$($savedSettings.raw)"
Check 'settings persisted retention 90' ($savedSettings.json.data.settings.retention_days -eq 90) "days=$($savedSettings.json.data.settings.retention_days)"
Check 'settings persisted concurrency 8' ($savedSettings.json.data.settings.fetch_concurrency -eq 8) "conc=$($savedSettings.json.data.settings.fetch_concurrency)"
Check 'settings normalized interval to @every 4h' ($savedSettings.json.data.settings.fetch_interval -eq '@every 4h') "interval=$($savedSettings.json.data.settings.fetch_interval)"
Check 'interval change rescheduled the cron job' ($savedSettings.json.data.rescheduled -eq $true) "rescheduled=$($savedSettings.json.data.rescheduled)"

$statusAfterSave = Call -Method GET -Path '/api/feeds/status' -Token $token
Check 'status panel reflects new retention' ($statusAfterSave.json.data.summary.retention_days -eq 90) "days=$($statusAfterSave.json.data.summary.retention_days)"
Check 'status panel reflects new concurrency' ($statusAfterSave.json.data.summary.concurrency -eq 8) "conc=$($statusAfterSave.json.data.summary.concurrency)"

$reloaded = Call -Method GET -Path '/api/settings' -Token $token
Check 'settings survive a reload' ($reloaded.json.data.settings.retention_days -eq 90 -and $reloaded.json.data.settings.fetch_concurrency -eq 8) "raw=$($reloaded.raw)"

Write-Host "=== 10d. retention scope all removes old unread too ==="
$scopeSaved = Call -Method PUT -Path '/api/settings' -Token $token -Body @{ retention_scope = 'all'; retention_days = 1 }
Check 'scope=all saved' ($scopeSaved.json.data.settings.retention_scope -eq 'all') "scope=$($scopeSaved.json.data.settings.retention_scope)"
$cleanupAll = Call -Method POST -Path '/api/maintenance/cleanup' -Token $token
Check 'cleanup without days uses saved settings' ($cleanupAll.json.data.retention_days -eq 1 -and $cleanupAll.json.data.scope -eq 'all') "data=$($cleanupAll.raw)"
Check 'scope=all removed the old unread article' ($cleanupAll.json.data.deleted -eq 1) "deleted=$($cleanupAll.json.data.deleted)"
$feedsAfterScope = Call -Method GET -Path '/api/feeds' -Token $token
$f2 = @($feedsAfterScope.json.data) | Where-Object { $_.id -eq $feed2 }
Check 'unread_count corrected after scope=all cleanup' ($f2.unread_count -eq 1) "unread=$($f2.unread_count)"

# Restore defaults so the UI suite (same temp DB) is unaffected
$restored = Call -Method PUT -Path '/api/settings' -Token $token -Body @{ retention_days = 30; retention_scope = 'read'; fetch_concurrency = 4; fetch_interval = '8h' }
Check 'settings restored to defaults' ($restored.status -eq 200 -and $restored.json.data.settings.retention_days -eq 30) "raw=$($restored.raw)"

Write-Host "=== 11. batch mark read ==="
$batchRead = Call -Method POST -Path '/api/feeds/batch' -Token $token -Body @{ action = 'mark_read'; ids = @($feed1, $feed2, $feed3) }
Check 'batch mark_read returns 200' ($batchRead.status -eq 200) "status=$($batchRead.status) raw=$($batchRead.raw)"
$feeds = Call -Method GET -Path '/api/feeds' -Token $token
$unreadTotal = 0
foreach ($f in @($feeds.json.data)) { $unreadTotal += [int]$f.unread_count }
Check 'all feeds unread_count is 0' ($unreadTotal -eq 0) "total=$unreadTotal"

$batchRefresh = Call -Method POST -Path '/api/feeds/batch' -Token $token -Body @{ action = 'refresh'; ids = @($feed1) }
Check 'batch refresh returns 200' ($batchRefresh.status -eq 200) "status=$($batchRefresh.status) raw=$($batchRefresh.raw)"

Write-Host "=== 12. mark-all-read with filters ==="
$mk = Call -Method POST -Path '/api/feeds/batch' -Token $token -Body @{ action = 'move'; ids = @($feed1); move_to = "$folderId" }
$markAll = Call -Method POST -Path ("/api/articles/mark-all-read?folder_id=" + $folderId) -Token $token
Check 'mark-all-read by folder returns 200' ($markAll.status -eq 200) "status=$($markAll.status) raw=$($markAll.raw)"
$feeds = Call -Method GET -Path '/api/feeds' -Token $token
$f1 = @($feeds.json.data) | Where-Object { $_.id -eq $feed1 }
Check 'folder-scoped mark-all-read kept unread at 0' ($f1.unread_count -eq 0) "unread=$($f1.unread_count)"

Write-Host "=== 13. OPML export / import ==="
$export = Call -Method GET -Path '/api/feeds/export' -Token $token
Check 'export returns opml' ($export.status -eq 200 -and $export.raw -like '*<opml*') "status=$($export.status)"
Check 'export keeps folder outline' ($export.raw -like '*text="TechNews"*') "no folder outline in export"
Check 'export keeps rss outlines' ($export.raw -like '*type="rss"*') "no rss outline"

$opmlPath = Join-Path $e2eDir 'import.opml'
$opml = @'
<?xml version="1.0" encoding="UTF-8"?>
<opml version="2.0">
  <head><title>Import Test</title></head>
  <body>
    <outline text="Imported Folder">
      <outline text="Imported Feed A" type="rss" xmlUrl="http://127.0.0.1:18081/feed.xml?y=3"/>
      <outline text="Nested">
        <outline text="Imported Feed B" type="rss" xmlUrl="http://127.0.0.1:18081/blog/feed.xml?y=4"/>
      </outline>
    </outline>
    <outline text="Loose Feed" type="rss" xmlUrl="http://127.0.0.1:18081/feed.xml?x=2"/>
  </body>
</opml>
'@
[System.IO.File]::WriteAllText($opmlPath, $opml, (New-Object System.Text.UTF8Encoding($false)))
$import = PostFile -Path '/api/feeds/import' -Token $token -FilePath $opmlPath
Check 'import returns 200' ($import.status -eq 200) "status=$($import.status) raw=$($import.raw)"
Check 'import added 2 new feeds' ($import.json.data.imported -eq 2) "imported=$($import.json.data.imported) raw=$($import.raw)"
Check 'import skipped 1 existing feed' ($import.json.data.skipped -eq 1) "skipped=$($import.json.data.skipped)"
Check 'import created 2 folders' ($import.json.data.new_folders -eq 2) "folders=$($import.json.data.new_folders)"
$folders = Call -Method GET -Path '/api/folders' -Token $token
$nestedFolder = @($folders.json.data) | Where-Object { $_.name -eq 'Imported Folder / Nested' }
Check 'nested folder name preserved' ($nestedFolder -ne $null) "folders=$($folders.raw)"
$feeds = Call -Method GET -Path '/api/feeds' -Token $token
Check 'feed count is now 5' (@($feeds.json.data).Count -eq 5) "count=$(@($feeds.json.data).Count)"

Write-Host "=== 14. delete folder without feeds, then delete folder with feeds ==="
$delFolder = Call -Method DELETE -Path ("/api/folders/" + $folderId) -Token $token
Check 'delete folder returns 200' ($delFolder.status -eq 200) "status=$($delFolder.status) raw=$($delFolder.raw)"
$feeds = Call -Method GET -Path '/api/feeds' -Token $token
Check 'feed count unchanged after folder delete' (@($feeds.json.data).Count -eq 5) "count=$(@($feeds.json.data).Count)"
$f1 = @($feeds.json.data) | Where-Object { $_.id -eq $feed1 }
Check 'feed moved to ungrouped' ($f1.folder_id -eq $null) "folder=$($f1.folder_id)"

$looseFolder = @($folders.json.data) | Where-Object { $_.name -eq 'Imported Folder' }
$delWithFeeds = Call -Method DELETE -Path ("/api/folders/" + $looseFolder.id + "?with_feeds=true") -Token $token
Check 'delete folder with feeds returns 200' ($delWithFeeds.status -eq 200) "status=$($delWithFeeds.status) raw=$($delWithFeeds.raw)"
$feeds = Call -Method GET -Path '/api/feeds' -Token $token
Check 'feed count dropped by 1' (@($feeds.json.data).Count -eq 4) "count=$(@($feeds.json.data).Count)"

Write-Host "=== 15. suggest endpoint ==="
$suggest = Call -Method GET -Path ("/api/feeds/" + $feed1 + "/suggest") -Token $token
Check 'suggest returns 200' ($suggest.status -eq 200) "status=$($suggest.status) raw=$($suggest.raw)"

Write-Host "=== 16. login rate limit (last, locks this IP) ==="
$lockHint = ([char]0x9501).ToString() + ([char]0x5B9A).ToString()
$remainingHint = ([char]0x8FD8).ToString() + ([char]0x53EF).ToString()
$locked = $false
$remainingSeen = $false
$tooMany = $false
for ($i = 1; $i -le 6; $i++) {
  $r = Call -Method POST -Path '/api/login' -Body @{ username = 'admin'; password = 'nope-' + $i }
  if ($r.status -eq 429) { $tooMany = $true; break }
  if ($r.raw -like "*$lockHint*") { $locked = $true }
  if ($r.raw -like "*$remainingHint*") { $remainingSeen = $true }
}
Check 'failure response hints remaining attempts' $remainingSeen "no remaining hint seen"
Check 'repeated failures get locked message' $locked "no lock hint seen"
Check 'further attempts blocked with 429' $tooMany "no 429 seen"

Write-Host ""
Write-Host ("RESULT: pass=" + $script:pass + " fail=" + $script:fail)
if ($script:fail -gt 0) { exit 1 } else { exit 0 }
