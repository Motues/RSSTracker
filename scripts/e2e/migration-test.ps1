# 迁移后功能验证（ASCII only）
$ErrorActionPreference = 'Continue'
$base = 'http://127.0.0.1:14080'
$pass = 0; $fail = 0
function Check { param([string]$N, $C, [string]$D = ''); if ($C) { $script:pass++; Write-Host ("PASS  " + $N) } else { $script:fail++; Write-Host ("FAIL  " + $N + "  ->  " + $D) } }

function ReadErrorBody { param($Ex, $ED); try { if ($ED -ne $null -and [string]$ED.Message -ne '') { return [string]$ED.Message } } catch { }; try { $r = $Ex.Response; if ($r -eq $null) { return '' }; $s = $r.GetResponseStream(); if ($s -eq $null) { return '' }; return (New-Object System.IO.StreamReader($s)).ReadToEnd() } catch { return '' } }

function Call {
  param([string]$Method, [string]$Path, [string]$Token = '', $Body = $null)
  $h = @{}; if ($Token) { $h['Authorization'] = "Bearer $Token" }
  $p = @{ Uri = "$base$Path"; Method = $Method; Headers = $h; TimeoutSec = 240; UseBasicParsing = $true }
  if ($Body -ne $null) { $p['Body'] = (ConvertTo-Json -InputObject $Body -Depth 8 -Compress); $p['ContentType'] = 'application/json' }
  try { $r = Invoke-WebRequest @p; $j = $null; try { $j = ConvertFrom-Json $r.Content } catch { }; return [pscustomobject]@{ status = [int]$r.StatusCode; json = $j; raw = $r.Content } }
  catch { $s = 0; if ($_.Exception.Response -ne $null) { $s = [int]$_.Exception.Response.StatusCode }; $raw = ReadErrorBody $_.Exception $_.ErrorDetails; $j = $null; try { $j = ConvertFrom-Json $raw } catch { }; return [pscustomobject]@{ status = $s; json = $j; raw = $raw } }
}

$login = Call -Method POST -Path '/api/login' -Body @{ username = 'admin'; password = 'testpass' }
Check 'login after migration' ($login.status -eq 200) "status=$($login.status) raw=$($login.raw)"
$token = $login.json.token

$articles = Call -Method GET -Path '/api/articles?read_status=all&size=50' -Token $token
Check 'legacy articles survived migration' ($articles.json.data.total_articles -eq 2) "total=$($articles.json.data.total_articles) raw=$($articles.raw)"
$titles = @($articles.json.data.articles | ForEach-Object { $_.title })
Check 'legacy title one kept' ($titles -contains 'Legacy Article One') "titles=$($titles -join ',')"
Check 'legacy title two kept' ($titles -contains 'Legacy Article Two') "titles=$($titles -join ',')"
$feedTitles = @($articles.json.data.articles | ForEach-Object { $_.feed_title })
Check 'legacy feeds still linked' (($feedTitles -contains 'Legacy Feed One') -and ($feedTitles -contains 'Legacy Feed Two')) "feed_titles=$($feedTitles -join ',')"

$readState = @($articles.json.data.articles | Where-Object { $_.title -eq 'Legacy Article Two' })[0]
Check 'legacy read state preserved' ($readState.is_read -eq $true) "is_read=$($readState.is_read)"

$add = Call -Method POST -Path '/api/feeds' -Token $token -Body @{ url = 'http://127.0.0.1:18081/feed.xml?x=2' }
Check 'new feed accepted after migration' ($add.status -eq 200) "status=$($add.status) raw=$($add.raw)"
Check 'duplicate GUIDs across feeds now allowed (2 inserted)' ($add.json.data.new_articles -eq 2) "new=$($add.json.data.new_articles) raw=$($add.raw)"
Check 'item older than retention skipped' ($add.json.data.skipped_old -eq 1) "skipped=$($add.json.data.skipped_old) raw=$($add.raw)"

$articles = Call -Method GET -Path '/api/articles?read_status=all&size=50' -Token $token
Check 'total articles is 4 after insert' ($articles.json.data.total_articles -eq 4) "total=$($articles.json.data.total_articles)"

$search = Call -Method GET -Path '/api/articles?read_status=all&q=zebra' -Token $token
Check 'search works on migrated db' ($search.json.data.total_articles -eq 1) "total=$($search.json.data.total_articles)"

$ancient = Call -Method GET -Path '/api/articles?read_status=all&q=walrus' -Token $token
Check 'ancient item never imported after migration' ($ancient.json.data.total_articles -eq 0) "total=$($ancient.json.data.total_articles)"

$settings = Call -Method GET -Path '/api/settings' -Token $token
Check 'settings readable on migrated db' ($settings.status -eq 200 -and $settings.json.data.settings.retention_days -eq 30) "status=$($settings.status) raw=$($settings.raw)"

Write-Host ""
Write-Host ("RESULT: pass=" + $script:pass + " fail=" + $script:fail)
if ($script:fail -gt 0) { exit 1 } else { exit 0 }
