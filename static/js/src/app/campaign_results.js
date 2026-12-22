var map = null
var doPoll = true;

// statuses is a helper map to point result statuses to ui classes
var statuses = {
    "Email Sent": {
        color: "#1abc9c",
        label: "text-bg-success",
        icon: "fa-envelope",
        point: "ct-point-sent"
    },
    "Emails Sent": {
        color: "#1abc9c",
        label: "text-bg-success",
        icon: "fa-envelope",
        point: "ct-point-sent"
    },
    "In progress": {
        label: "text-bg-primary"
    },
    "Queued": {
        label: "text-bg-info"
    },
    "Completed": {
        label: "text-bg-success"
    },
    "Email Opened": {
        color: "#f9bf3b",
        label: "text-bg-warning",
        icon: "fa-envelope-open",
        point: "ct-point-opened"
    },
    "Clicked Link": {
        color: "#F39C12",
        label: "label-clicked",
        icon: "fa-mouse-pointer",
        point: "ct-point-clicked"
    },
    "Success": {
        color: "#f05b4f",
        label: "text-bg-danger",
        icon: "fa-exclamation",
        point: "ct-point-clicked"
    },
    //not a status, but is used for the campaign timeline and user timeline
    "Email Reported": {
        color: "#45d6ef",
        label: "text-bg-info",
        icon: "fa-bullhorn",
        point: "ct-point-reported"
    },
    "Error": {
        color: "#6c7a89",
        label: "text-bg-secondary",
        icon: "fa-times",
        point: "ct-point-error"
    },
    "Error Sending Email": {
        color: "#6c7a89",
        label: "text-bg-secondary",
        icon: "fa-times",
        point: "ct-point-error"
    },
    "Submitted Data": {
        color: "#f05b4f",
        label: "text-bg-danger",
        icon: "fa-exclamation",
        point: "ct-point-clicked"
    },
    "Unknown": {
        color: "#6c7a89",
        label: "text-bg-secondary",
        icon: "fa-question",
        point: "ct-point-error"
    },
    "Sending": {
        color: "#428bca",
        label: "text-bg-primary",
        icon: "fa-spinner",
        point: "ct-point-sending"
    },
    "Retrying": {
        color: "#6c7a89",
        label: "text-bg-secondary",
        icon: "fa-clock-o",
        point: "ct-point-error"
    },
    "Scheduled": {
        color: "#428bca",
        label: "text-bg-primary",
        icon: "fa-clock-o",
        point: "ct-point-sending"
    },
    "Campaign Created": {
        label: "text-bg-success",
        icon: "fa-rocket"
    }
}

var statusMapping = {
    "Email Sent": "sent",
    "Email Opened": "opened",
    "Clicked Link": "clicked",
    "Submitted Data": "submitted_data",
    "Email Reported": "reported",
}

// This is an underwhelming attempt at an enum
// until I have time to refactor this appropriately.
var progressListing = [
    "Email Sent",
    "Email Opened",
    "Clicked Link",
    "Submitted Data"
]

var campaign = {}
var bubbles = []

function dismiss() {
    $("#modal\\.flashes").empty()
    hideModal()
    $("#resultsTable").dataTable().DataTable().clear().draw()
}

// Deletes a campaign after prompting the user
function deleteCampaign() {
    Swal.fire({
        title: "Are you sure?",
        text: "This will delete the campaign. This can't be undone!",
        icon: "warning",
        animation: false,
        showCancelButton: true,
        confirmButtonText: "Delete Campaign",
        confirmButtonColor: "#428bca",
        reverseButtons: true,
        allowOutsideClick: false,
        showLoaderOnConfirm: true,
        preConfirm: function () {
            return new Promise(function (resolve, reject) {
                api.campaignId.delete(campaign.id)
                    .done(function (msg) {
                        resolve()
                    })
                    .fail(function (data) {
                        reject(data.responseJSON.message)
                    })
            })
        }
    }).then(function (result) {
        if(result.value){
            Swal.fire(
                'Campaign Deleted!',
                'This campaign has been deleted!',
                'success'
            );
        }
        $('button:contains("OK")').on('click', function () {
            location.href = '/campaigns'
        })
    })
}

// Completes a campaign after prompting the user
// openReport opens the standalone, printable aggregate report for the
// current campaign in a new tab.
function openReport() {
    window.open("/campaigns/" + campaign.id + "/report", "_blank")
}

function completeCampaign() {
    Swal.fire({
        title: "Are you sure?",
        text: "Gophish will stop processing events for this campaign",
        icon: "warning",
        animation: false,
        showCancelButton: true,
        confirmButtonText: "Complete Campaign",
        confirmButtonColor: "#428bca",
        reverseButtons: true,
        allowOutsideClick: false,
        showLoaderOnConfirm: true,
        preConfirm: function () {
            return new Promise(function (resolve, reject) {
                api.campaignId.complete(campaign.id)
                    .done(function (msg) {
                        resolve()
                    })
                    .fail(function (data) {
                        reject(data.responseJSON.message)
                    })
            })
        }
    }).then(function (result) {
        if (result.value){
            Swal.fire(
                'Campaign Completed!',
                'This campaign has been completed!',
                'success'
            );
            $('#complete_button').hide();
            $('#completed_badge').show();
            doPoll = false;
        }
    })
}

// isScrubbed returns true if the campaign has been anonymized. Go marshals a
// zero time as "0001-01-01T00:00:00Z", so treat that as "not scrubbed".
function isScrubbed() {
    return campaign.scrubbed_date && campaign.scrubbed_date.indexOf("0001-01-01") !== 0
}

// isZeroDate returns true for an unset Go time
function isZeroDate(d) {
    return !d || d.indexOf("0001-01-01") === 0
}

// autoCompleteMoment returns the moment a campaign will be auto-completed, or
// null if it hasn't opted in
function autoCompleteMoment(c) {
    if (!c.auto_complete_after_days || c.auto_complete_after_days <= 0) {
        return null
    }
    var ref = !isZeroDate(c.send_by_date) ? c.send_by_date : c.launch_date
    if (isZeroDate(ref)) {
        return null
    }
    return moment.utc(ref).local().add(c.auto_complete_after_days, "days")
}

// hasFailedResults returns true if any recipient is currently in an Error
// state, i.e. the email failed to send and can be resent.
function hasFailedResults() {
    return (campaign.results || []).some(function (r) {
        return r.status === "Error"
    })
}

// reflectCampaignState keeps the toolbar and title badges in sync with the
// current campaign state. It hides actions that don't apply in the current
// state
function reflectCampaignState() {
    if (campaign.status == "Completed") {
        $('#complete_button').hide();
        $('#completed_badge').show();
        doPoll = false;
    }
    $('#resend_failed_button').toggle(hasFailedResults());
    if (isScrubbed()) {
        $('#scrub_button').hide();
        $('#anonymized_badge').show();
    }
}

// Anonymizes a campaign after prompting the user. This is irreversible.
function scrubCampaign() {
    Swal.fire({
        title: "Are you sure?",
        text: "This permanently removes recipient names, email addresses, IP addresses and submitted data from this campaign, keeping only the aggregate results. This cannot be undone.",
        icon: "warning",
        animation: false,
        showCancelButton: true,
        confirmButtonText: "Anonymize Campaign",
        confirmButtonColor: "#d9534f",
        reverseButtons: true,
        allowOutsideClick: false,
        showLoaderOnConfirm: true,
        preConfirm: function () {
            return new Promise(function (resolve, reject) {
                api.campaignId.scrub(campaign.id)
                    .done(function (msg) {
                        resolve()
                    })
                    .fail(function (data) {
                        reject(data.responseJSON.message)
                    })
            })
        }
    }).then(function (result) {
        if (result.value) {
            Swal.fire(
                'Campaign Anonymized!',
                'Recipient data has been removed from this campaign.',
                'success'
            );
            $('#scrub_button').hide();
            $('#anonymized_badge').show();
            // Reload so the results table reflects the scrubbed data.
            load();
        }
    })
}

// Exports campaign results as a CSV file
function exportAsCSV(scope) {
    exportHTML = $("#exportButton").html()
    var csvScope = null
    var filename = campaign.name + ' - ' + capitalize(scope) + '.csv'
    switch (scope) {
        case "results":
            csvScope = campaign.results
            break;
        case "events":
            csvScope = campaign.timeline
            break;
    }
    if (!csvScope) {
        return
    }
    $("#exportButton").html('<i class="fa fa-spinner fa-spin"></i>')
    var csvString = Papa.unparse(csvScope, {
        'escapeFormulae': true
    })
    // Prepend a UTF-8 BOM so Excel correctly detects the
    // encoding instead of garbling non-ASCII names
    var csvData = new Blob(['\uFEFF' + csvString], {
        type: 'text/csv;charset=utf-8;'
    });
    if (navigator.msSaveBlob) {
        navigator.msSaveBlob(csvData, filename);
    } else {
        var csvURL = window.URL.createObjectURL(csvData);
        var dlLink = document.createElement('a');
        dlLink.href = csvURL;
        dlLink.setAttribute('download', filename)
        document.body.appendChild(dlLink)
        dlLink.click();
        document.body.removeChild(dlLink)
    }
    $("#exportButton").html(exportHTML)
}

function replay(event_idx) {
    request = campaign.timeline[event_idx]
    details = JSON.parse(request.details)
    url = null
    form = $('<form>').attr({
        method: 'POST',
        target: '_blank',
    })
    /* Create a form object and submit it */
    $.each(Object.keys(details.payload), function (i, param) {
        if (param == "rid") {
            return true;
        }
        if (param == "__original_url") {
            url = details.payload[param];
            return true;
        }
        $('<input>').attr({
            name: param,
        }).val(details.payload[param]).appendTo(form);
    })
    /* Ensure we know where to send the user */
    // Prompt for the URL
    Swal.fire({
        title: 'Where do you want the credentials submitted to?',
        input: 'text',
        showCancelButton: true,
        inputPlaceholder: "http://example.com/login",
        inputValue: url || "",
        inputValidator: function (value) {
            return new Promise(function (resolve, reject) {
                if (value) {
                    resolve();
                } else {
                    reject('Invalid URL.');
                }
            });
        }
    }).then(function (result) {
        if (result.value){
            url = result.value
            submitForm()
        }
    })
    return
    submitForm()

    function submitForm() {
        form.attr({
            action: url
        })
        form.appendTo('body').submit().remove()
    }
}

/**
 * Returns an HTML string that displays the OS and browser that clicked the link
 * or submitted credentials.
 * 
 * @param {object} event_details - The "details" parameter for a campaign
 *  timeline event
 * 
 */
var renderDevice = function (event_details) {
    // Events created outside the phishing server (API, imports, seed data)
    // may carry no browser details at all.
    if (!event_details.browser || !event_details.browser['user-agent']) {
        return ''
    }
    var ua = bowser.parse(event_details.browser['user-agent'])
    var detailsString = '<div class="timeline-device-details">'

    var deviceIcon = 'laptop'
    if (ua.platform.type) {
        if (ua.platform.type == 'tablet' || ua.platform.type == 'mobile') {
            deviceIcon = ua.platform.type
        }
    }

    var deviceVendor = ''
    if (ua.platform.vendor) {
        deviceVendor = ua.platform.vendor.toLowerCase()
        if (deviceVendor == 'microsoft') deviceVendor = 'windows'
    }

    var deviceName = 'Unknown'
    if (ua.os.name) {
        deviceName = ua.os.name
        if (deviceName == "macOS") {
            deviceVendor = 'apple'
        } else if (deviceName == "Windows") {
            deviceVendor = 'windows'
        }
        if (ua.platform.vendor && ua.platform.model) {
            deviceName = ua.platform.vendor + ' ' + ua.platform.model
        }
    }

    if (ua.os.version) {
        deviceName = deviceName + ' (OS Version: ' + ua.os.version + ')'
    }

    deviceString = '<div class="timeline-device-os"><span class="fa fa-stack">' +
        '<i class="fa fa-' + escapeHtml(deviceIcon) + ' fa-stack-2x"></i>' +
        '<i class="fa fa-vendor-icon fa-' + escapeHtml(deviceVendor) + ' fa-stack-1x"></i>' +
        '</span> ' + escapeHtml(deviceName) + '</div>'

    detailsString += deviceString

    var deviceBrowser = 'Unknown'
    var browserIcon = 'info-circle'
    var browserVersion = ''

    if (ua.browser && ua.browser.name) {
        deviceBrowser = ua.browser.name
        // Handle the "mobile safari" case
        deviceBrowser = deviceBrowser.replace('Mobile ', '')
        if (deviceBrowser) {
            browserIcon = deviceBrowser.toLowerCase()
            if (browserIcon == 'ie') browserIcon = 'internet-explorer'
        }
        browserVersion = '(Version: ' + ua.browser.version + ')'
    }

    // The browser name and version come from the visitor's User-Agent header
    // and are attacker-controlled: bowser's fallback parser keeps markup.
    var browserString = '<div class="timeline-device-browser"><span class="fa fa-stack">' +
        '<i class="fa fa-' + escapeHtml(browserIcon) + ' fa-stack-1x"></i></span> ' +
        escapeHtml(deviceBrowser) + ' ' + escapeHtml(browserVersion) + '</div>'

    detailsString += browserString

    var addressString = '<div class="timeline-device-address"><span class="fa fa-stack">' +
        '<i class="fa fa-map-marker fa-stack-1x"></i></span> ' +
        escapeHtml(event_details.browser['address'] || 'Unknown') + '</div>'

    detailsString += addressString

    var userAgentString = '<div class="timeline-device-useragent"><span class="fa fa-stack">' +
        '<i class="fa fa-terminal fa-stack-1x"></i></span> ' +
        escapeHtml(event_details.browser['user-agent'] || 'Unknown') + '</div>'

    detailsString += userAgentString

    detailsString += '</div>'
    return detailsString
}

function renderTimeline(data) {
    record = {
        "id": data[0],
        "first_name": data[2],
        "last_name": data[3],
        "email": data[4],
        "position": data[5],
        "status": data[6],
        "reported": data[7],
        "send_date": data[8]
    }
    results = '<div class="timeline col-sm-12">' +
        '<h6>Timeline for ' + escapeHtml(record.first_name) + ' ' + escapeHtml(record.last_name) +
        '</h6><span class="subtitle">Email: ' + escapeHtml(record.email) +
        '<br>Result ID: ' + escapeHtml(record.id) + '</span>' +
        '<div class="timeline-graph col-sm-6">'
    $.each(campaign.timeline, function (i, event) {
        if (!event.email || event.email == record.email) {
            // Add the event
            results += '<div class="timeline-entry">' +
                '    <div class="timeline-bar"></div>'
            results +=
                '    <div class="timeline-icon ' + statuses[event.message].label + '">' +
                '    <i class="fa ' + statuses[event.message].icon + '"></i></div>' +
                '    <div class="timeline-message">' + escapeHtml(event.message) +
                '    <span class="timeline-date">' + moment.utc(event.time).local().format('MMMM Do YYYY h:mm:ss a') + '</span>'
            if (event.details) {
                details = JSON.parse(event.details)
                if (event.message == "Clicked Link" || event.message == "Submitted Data") {
                    deviceView = renderDevice(details)
                    if (deviceView) {
                        results += deviceView
                    }
                }
                if (event.message == "Submitted Data") {
                    results += '<div class="timeline-replay-button"><button data-idx="' + i + '" class="btn btn-success replay_button">'
                    results += '<i class="fa fa-refresh"></i> Replay Credentials</button></div>'
                    results += '<div class="timeline-event-details"><i class="fa fa-caret-right"></i> View Details</div>'
                }
                if (event.message == "Clicked Link" && details.payload &&
                    Object.keys(details.payload).some(function (param) { return param != "rid" })) {
                    results += '<div class="timeline-event-details"><i class="fa fa-caret-right"></i> View Details</div>'
                }
                if (details.payload) {
                    results += '<div class="timeline-event-results">'
                    results += '    <table class="table table-condensed table-bordered table-striped">'
                    results += '        <thead><tr><th>Parameter</th><th>Value(s)</tr></thead><tbody>'
                    $.each(Object.keys(details.payload), function (i, param) {
                        if (param == "rid") {
                            return true;
                        }
                        results += '    <tr>'
                        results += '        <td>' + escapeHtml(param) + '</td>'
                        results += '        <td>' + escapeHtml(details.payload[param]) + '</td>'
                        results += '    </tr>'
                    })
                    results += '       </tbody></table>'
                    results += '</div>'
                }
                if (details.error) {
                    results += '<div class="timeline-event-details"><i class="fa fa-caret-right"></i> View Details</div>'
                    results += '<div class="timeline-event-results">'
                    results += '<span class="badge text-bg-secondary">Error</span> ' + escapeHtml(details.error)
                    results += '</div>'
                }
            }
            results += '</div></div>'
        }
    })
    // Add the scheduled send event at the bottom
    if (record.status == "Scheduled" || record.status == "Retrying") {
        results += '<div class="timeline-entry">' +
            '    <div class="timeline-bar"></div>'
        results +=
            '    <div class="timeline-icon ' + statuses[record.status].label + '">' +
            '    <i class="fa ' + statuses[record.status].icon + '"></i></div>' +
            '    <div class="timeline-message">' + "Scheduled to send at " + record.send_date + '</span>'
    }
    results += '</div></div>'
    return results
}

var timelineChart = null

// One lane per event type (roughly chronological, bottom to top) instead of
// stacking every event from every recipient onto a single row - on a large
// campaign that single row was an unreadable wall of overlapping dots.
var timelineCategories = [
    "Email Sent",
    "Error Sending Email",
    "Email Opened",
    "Clicked Link",
    "Submitted Data",
    "Email Reported"
]

// timelineChartData maps the {x, y, email, message, marker} point shape
// used at call sites. y is the event message string, matched against
// timelineCategories to place the point in its lane.
function timelineChartData(points) {
    return points.map(function (p) {
        return {
            value: [p.x, p.y],
            email: p.email,
            message: p.message,
            itemStyle: {
                color: p.marker.fillColor
            }
        }
    })
}

var renderTimelineChart = function (chartopts) {
    timelineChart = echarts.init(document.getElementById('timeline_chart'), null, {
        height: 280
    })
    timelineChart.setOption({
        title: {
            text: 'Campaign Timeline'
        },
        grid: {
            top: 40,
            bottom: 60,
            left: '1%',
            right: '2%',
            containLabel: true
        },
        xAxis: {
            type: 'time'
        },
        yAxis: {
            type: 'category',
            data: timelineCategories
        },
        dataZoom: [{
            type: 'inside',
            filterMode: 'none'
        }, {
            type: 'slider',
            filterMode: 'none',
            height: 20,
            bottom: 10,
            showDataShadow: false
        }],
        tooltip: {
            trigger: 'item',
            formatter: function (params) {
                return moment(params.value[0]).format('dddd, MMM D h:mm:ss a') +
                    '<br>Event: ' + escapeHtml(params.data.message) + '<br>Email: <b>' + escapeHtml(params.data.email) + '</b>'
            }
        },
        legend: {
            show: false
        },
        series: [{
            type: 'scatter',
            symbol: 'circle',
            symbolSize: 10,
            itemStyle: {
                opacity: 0.85,
                borderColor: '#fff',
                borderWidth: 1
            },
            emphasis: {
                itemStyle: {
                    opacity: 1,
                    borderWidth: 2
                }
            },
            data: timelineChartData(chartopts['data'])
        }]
    })
    return timelineChart
}

var pieCharts = {}

/* Renders a pie chart using the provided chartopts */
var renderPieChart = function (chartopts) {
    var chart = echarts.init(document.getElementById(chartopts['elemId']))
    chart.setOption({
        title: [{
            text: chartopts['title'],
            left: 'center',
            top: '0%',
            textStyle: {
                fontSize: 14
            }
        }, {
            text: String(chartopts['data'][0].count),
            left: 'center',
            top: '58%',
            textVerticalAlign: 'middle',
            textStyle: {
                fontSize: 24,
                fontWeight: 'bold',
                color: chartopts['colors'][0],
                fontFamily: 'Helvetica,Arial,sans-serif'
            }
        }],
        tooltip: {
            formatter: function (params) {
                if (params.name === '') {
                    return ''
                }
                return '<span style="color:' + params.color + '">\u25CF</span>' + params.name + ': <b>' + params.value + '%</b><br/>'
            }
        },
        series: [{
            type: 'pie',
            center: ['50%', '58%'],
            radius: ['55%', '78%'],
            label: {
                show: false
            },
            data: chartopts['data'].map(function (d, i) {
                return {
                    name: d.name,
                    value: d.y,
                    itemStyle: {
                        color: chartopts['colors'][i]
                    }
                }
            })
        }]
    })
    pieCharts[chartopts['elemId']] = chart
    return chart
}

/* Updates the bubbles on the map

@param {campaign.result[]} results - The campaign results to process
*/
var updateMap = function (results) {
    if (!map) {
        return
    }
    bubbles = []
    $.each(campaign.results, function (i, result) {
        // Check that it wasn't an internal IP
        if (result.latitude == 0 && result.longitude == 0) {
            return true;
        }
        newIP = true
        $.each(bubbles, function (i, bubble) {
            if (bubble.ip == result.ip) {
                bubbles[i].radius += 1
                bubbles[i].symbolSize = 8 + (bubbles[i].radius - 2) * 4
                newIP = false
                return false
            }
        })
        if (newIP) {
            bubbles.push({
                ip: result.ip,
                name: result.ip,
                radius: 2,
                symbolSize: 8,
                value: [result.longitude, result.latitude]
            })
        }
    })
    map.setOption({
        series: [{
            name: 'targets',
            data: bubbles
        }]
    })
}

/**
 * Creates a status label for use in the results datatable
 * @param {string} status
 * @param {moment(datetime)} send_date
 * @param {string} rid
 */
function createStatusLabel(status, send_date, rid) {
    var label = statuses[status].label || "text-bg-secondary";
    var statusColumn = "<span class=\"badge " + label + "\">" + status + "</span>"
    // Add the tooltip if the email is scheduled to be sent
    if (status == "Scheduled" || status == "Retrying") {
        var sendDateMessage = "Scheduled to send at " + send_date
        statusColumn = "<span class=\"badge " + label + "\" data-bs-toggle=\"tooltip\" data-bs-placement=\"top\" data-bs-html=\"true\" title=\"" + sendDateMessage + "\">" + status + "</span>"
    }
    // Let the admin retry a single failed send without recreating the
    // whole campaign
    if (status == "Error" && canModifyObjects()) {
        statusColumn += " <i role=\"button\" class=\"fa fa-repeat text-muted resend_button\" data-bs-toggle=\"tooltip\" title=\"Resend\" data-rid=\"" + escapeHtml(rid) + "\"></i>"
    }
    return statusColumn
}

/* poll - Queries the API and updates the UI with the results
 *
 * Updates:
 * * Timeline Chart
 * * Email (Donut) Chart
 * * Map Bubbles
 * * Datatables
 */
function poll() {
    api.campaignId.results(campaign.id)
        .done(function (c) {
            campaign = c
            /* Update the timeline */
            var timeline_series_data = []
            $.each(campaign.timeline, function (i, event) {
                var event_date = moment.utc(event.time).local()
                timeline_series_data.push({
                    email: event.email,
                    message: event.message,
                    x: event_date.valueOf(),
                    y: event.message,
                    marker: {
                        fillColor: statuses[event.message].color
                    }
                })
            })
            timelineChart.setOption({
                series: [{
                    data: timelineChartData(timeline_series_data)
                }]
            })
            /* Update the results donut chart */
            var email_series_data = {}
            // Load the initial data
            Object.keys(statusMapping).forEach(function (k) {
                email_series_data[k] = 0
            });
            $.each(campaign.results, function (i, result) {
                email_series_data[result.status]++;
                if (result.reported) {
                    email_series_data['Email Reported']++
                }
                // Backfill status values
                var step = progressListing.indexOf(result.status)
                for (var i = 0; i < step; i++) {
                    email_series_data[progressListing[i]]++
                }
            })
            $.each(email_series_data, function (status, count) {
                var email_data = []
                if (!(status in statusMapping)) {
                    return true
                }
                email_data.push({
                    name: status,
                    y: Math.floor((count / campaign.results.length) * 100),
                    count: count
                })
                email_data.push({
                    name: '',
                    y: 100 - Math.floor((count / campaign.results.length) * 100)
                })
                var chart = pieCharts[statusMapping[status] + '_chart']
                chart.setOption({
                    // The count in the middle of the donut is the second
                    // title (see renderPieChart); without updating it the
                    // ring changed on refresh but the number did not.
                    title: [{}, {
                        text: String(count)
                    }],
                    series: [{
                        data: email_data.map(function (d, i) {
                            return {
                                name: d.name,
                                value: d.y,
                                itemStyle: {
                                    color: [statuses[status].color, '#dddddd'][i]
                                }
                            }
                        })
                    }]
                })
            })

            /* Update the datatable */
            resultsTable = $("#resultsTable").DataTable()
            resultsTable.rows().every(function (i, tableLoop, rowLoop) {
                var row = this.row(i)
                var rowData = row.data()
                var rid = rowData[0]
                $.each(campaign.results, function (j, result) {
                    if (result.id == rid) {
                        rowData[8] = moment(result.send_date).format('MMMM Do YYYY, h:mm:ss a')
                        rowData[7] = result.reported
                        rowData[6] = result.status
                        resultsTable.row(i).data(rowData)
                        if (row.child.isShown()) {
                            $(row.node()).find("#caret").removeClass("fa-caret-right")
                            $(row.node()).find("#caret").addClass("fa-caret-down")
                            row.child(renderTimeline(row.data()))
                        }
                        return false
                    }
                })
            })
            resultsTable.draw(false)
            /* Update the map information */
            updateMap(campaign.results)
            initTooltips()
            $("#refresh_message").hide()
            $("#refresh_btn").show()
        })
}

function load() {
    campaign.id = window.location.pathname.split('/').slice(-1)[0]
    var use_map = JSON.parse(localStorage.getItem('gophish.use_map'))
    api.campaignId.results(campaign.id)
        .done(function (c) {
            campaign = c
            if (campaign) {
                $("title").text(c.name + " - Gophish")
                $("#loading").hide()
                $("#campaignResults").show()
                // Set the title (text only - the badges live in #page-title too)
                $("#page-title-text").text("Results for " + c.name)
                var templateLabel = c.template.id ?
                    "<a href=\"/templates?id=" + c.template.id + "\">" + escapeHtml(c.template.name) + "</a>" :
                    escapeHtml(c.template.name)
                var pageLabel = c.page.id ?
                    "<a href=\"/landing_pages?id=" + c.page.id + "\">" + escapeHtml(c.page.name) + "</a>" :
                    escapeHtml(c.page.name)
                var metaHtml =
                    "<span><i class=\"fa fa-envelope-o me-1\"></i>Template: " + templateLabel + "</span>" +
                    "<span><i class=\"fa fa-window-restore me-1\"></i>Landing Page: " + pageLabel + "</span>"
                var autoComplete = autoCompleteMoment(c)
                if (autoComplete && c.status != "Completed") {
                    metaHtml += "<span><i class=\"fa fa-clock-o me-1\"></i>Auto-completes " +
                        autoComplete.fromNow() + " (" + autoComplete.format("lll") + ")</span>"
                }
                $("#campaign-meta").html(metaHtml)
                reflectCampaignState()
                // Load the NIST Phish Scale assessment
                loadPhishScale()
                // Setup viewing the details of a result
                $("#resultsTable").on("click", ".timeline-event-details", function () {
                    // Show the parameters
                    payloadResults = $(this).parent().find(".timeline-event-results")
                    if (payloadResults.is(":visible")) {
                        $(this).find("i").removeClass("fa-caret-down")
                        $(this).find("i").addClass("fa-caret-right")
                        payloadResults.hide()
                    } else {
                        $(this).find("i").removeClass("fa-caret-right")
                        $(this).find("i").addClass("fa-caret-down")
                        payloadResults.show()
                    }
                })
                // Setup the results table
                resultsTable = $("#resultsTable").DataTable({
                    destroy: true,
                    "order": [
                        [2, "asc"]
                    ],
                    columnDefs: [{
                            orderable: false,
                            targets: "no-sort"
                        }, {
                            className: "details-control",
                            "targets": [1]
                        }, {
                            "visible": false,
                            "targets": [0, 8]
                        },
                        {
                            "render": function (data, type, row) {
                                return createStatusLabel(data, row[8], row[0])
                            },
                            "targets": [6]
                        },
                        {
                            className: "text-center",
                            "render": function (reported, type, row) {
                                if (type == "display") {
                                    if (reported) {
                                        return "<i class='fa fa-check-circle text-center text-success'></i>"
                                    }
                                    return "<i role='button' class='fa fa-times-circle text-center text-muted report_button' data-rid='" + escapeHtml(row[0]) + "'></i>"
                                }
                                return reported
                            },
                            "targets": [7]
                        }
                    ]
                });
                resultsTable.clear();
                var email_series_data = {}
                var timeline_series_data = []
                Object.keys(statusMapping).forEach(function (k) {
                    email_series_data[k] = 0
                });
                $.each(campaign.results, function (i, result) {
                    resultsTable.row.add([
                        result.id,
                        "<i id=\"caret\" class=\"fa fa-caret-right\"></i>",
                        escapeHtml(result.first_name) || "",
                        escapeHtml(result.last_name) || "",
                        escapeHtml(result.email) || "",
                        escapeHtml(result.position) || "",
                        result.status,
                        result.reported,
                        moment(result.send_date).format('MMMM Do YYYY, h:mm:ss a')
                    ])
                    email_series_data[result.status]++;
                    if (result.reported) {
                        email_series_data['Email Reported']++
                    }
                    // Backfill status values
                    var step = progressListing.indexOf(result.status)
                    for (var i = 0; i < step; i++) {
                        email_series_data[progressListing[i]]++
                    }
                })
                resultsTable.draw();
                // Setup tooltips
                initTooltips()
                // Setup the individual timelines
                $('#resultsTable tbody').on('click', 'td.details-control', function () {
                    var tr = $(this).closest('tr');
                    var row = resultsTable.row(tr);
                    if (row.child.isShown()) {
                        // This row is already open - close it
                        row.child.hide();
                        tr.removeClass('shown');
                        $(this).find("i").removeClass("fa-caret-down")
                        $(this).find("i").addClass("fa-caret-right")
                    } else {
                        // Open this row
                        $(this).find("i").removeClass("fa-caret-right")
                        $(this).find("i").addClass("fa-caret-down")
                        row.child(renderTimeline(row.data())).show();
                        tr.addClass('shown');
                    }
                });
                // Setup the graphs
                $.each(campaign.timeline, function (i, event) {
                    if (event.message == "Campaign Created") {
                        return true
                    }
                    var event_date = moment.utc(event.time).local()
                    timeline_series_data.push({
                        email: event.email,
                        message: event.message,
                        x: event_date.valueOf(),
                        y: event.message,
                        marker: {
                            fillColor: statuses[event.message].color
                        }
                    })
                })
                renderTimelineChart({
                    data: timeline_series_data
                })
                $.each(email_series_data, function (status, count) {
                    var email_data = []
                    if (!(status in statusMapping)) {
                        return true
                    }
                    email_data.push({
                        name: status,
                        y: Math.floor((count / campaign.results.length) * 100),
                        count: count
                    })
                    email_data.push({
                        name: '',
                        y: 100 - Math.floor((count / campaign.results.length) * 100)
                    })
                    var chart = renderPieChart({
                        elemId: statusMapping[status] + '_chart',
                        title: status,
                        name: status,
                        data: email_data,
                        colors: [statuses[status].color, '#dddddd']
                    })
                })

                if (use_map) {
                    $("#resultsMapContainer").show()
                    echarts.registerMap('world', window.GophishWorldMap)
                    map = echarts.init(document.getElementById("resultsMap"), null, {
                        height: 400
                    })
                    map.setOption({
                        tooltip: {
                            trigger: 'item',
                            formatter: function (params) {
                                return params.name
                            }
                        },
                        geo: {
                            map: 'world',
                            roam: false,
                            itemStyle: {
                                areaColor: '#ffffff',
                                borderColor: '#283F50'
                            },
                            emphasis: {
                                itemStyle: {
                                    areaColor: '#1abc9c'
                                }
                            }
                        },
                        series: [{
                            name: 'targets',
                            type: 'scatter',
                            coordinateSystem: 'geo',
                            data: [],
                            itemStyle: {
                                color: '#283F50'
                            }
                        }]
                    })
                }
                updateMap(campaign.results)
            }
            // Keep the toolbar/badges in sync as the campaign progresses.
            reflectCampaignState()
        })
        .fail(function () {
            $("#loading").hide()
            errorFlash(" Campaign not found!")
        })
}

var setRefresh

function refresh() {
    if (!doPoll) {
        return;
    }
    $("#refresh_message").show()
    $("#refresh_btn").hide()
    poll()
    clearTimeout(setRefresh)
    setRefresh = setTimeout(refresh, 60000)
};

// localDatetimeInputValue formats a Date the way <input type="datetime-local">
// expects (no timezone suffix), using the browser's local timezone.
function localDatetimeInputValue(date) {
    var offsetMs = date.getTimezoneOffset() * 60000
    return new Date(date.getTime() - offsetMs).toISOString().slice(0, 16)
}

function report_mail(rid, cid) {
    var nowValue = localDatetimeInputValue(new Date())
    Swal.fire({
        title: "Are you sure?",
        html: "This result will be flagged as reported (RID: " + rid + ")<br><br>" +
            "<label for='reportedDate'>Reported at:</label><br>" +
            "<input type='datetime-local' id='reportedDate' class='swal2-input' value='" + nowValue + "' max='" + nowValue + "'>",
        icon: "question",
        animation: false,
        showCancelButton: true,
        confirmButtonText: "Continue",
        confirmButtonColor: "#428bca",
        reverseButtons: true,
        allowOutsideClick: false,
        showLoaderOnConfirm: true,
        preConfirm: function () {
            var value = document.getElementById("reportedDate").value
            if (!value) {
                Swal.showValidationMessage("Please provide a reported date/time")
                return false
            }
            var reportedDate = new Date(value)
            if (reportedDate > new Date()) {
                Swal.showValidationMessage("Reported date/time can't be in the future")
                return false
            }
            return reportedDate.toISOString()
        }
    }).then(function (result) {
        if (result.value) {
            api.campaignId.report(cid, rid, result.value)
                .done(function () {
                    refresh()
                })
                .fail(function (data) {
                    Swal.fire({
                        title: 'Error',
                        text: data.responseJSON.message,
                        icon: 'error',
                        confirmButtonText: 'Close'
                    });
                })
        }
    })
}

// resend_mail resends a single result that previously failed to send
function resend_mail(rid, cid) {
    Swal.fire({
        title: "Are you sure?",
        text: "This will attempt to resend the email for this result (RID: " + rid + ")",
        icon: "question",
        animation: false,
        showCancelButton: true,
        confirmButtonText: "Resend",
        confirmButtonColor: "#428bca",
        reverseButtons: true,
        allowOutsideClick: false
    }).then(function (result) {
        if (result.value) {
            api.campaignId.resend(cid, rid)
                .done(function () {
                    successFlash("Result queued for resending")
                    refresh()
                })
                .fail(function (data) {
                    Swal.fire({
                        title: 'Error',
                        text: data.responseJSON.message,
                        icon: 'error',
                        confirmButtonText: 'Close'
                    });
                })
        }
    })
}

// resend_all_failed resends every result in the campaign that's currently
// in an Error state
function resend_all_failed(cid) {
    Swal.fire({
        title: "Are you sure?",
        text: "This will attempt to resend every failed email in this campaign.",
        icon: "question",
        animation: false,
        showCancelButton: true,
        confirmButtonText: "Resend All Failed",
        confirmButtonColor: "#428bca",
        reverseButtons: true,
        allowOutsideClick: false
    }).then(function (result) {
        if (result.value) {
            api.campaignId.resendFailed(cid)
                .done(function (data) {
                    successFlash(data.message)
                    refresh()
                })
                .fail(function (data) {
                    Swal.fire({
                        title: 'Error',
                        text: data.responseJSON.message,
                        icon: 'error',
                        confirmButtonText: 'Close'
                    });
                })
        }
    })
}

$(window).on('resize', function () {
    if (timelineChart) {
        timelineChart.resize()
    }
    if (map) {
        map.resize()
    }
    $.each(pieCharts, function (id, chart) {
        chart.resize()
    })
})

/* ---------------------------------------------------------------------------
 * NIST Phish Scale assessment
 *
 * The operator counts observable detection cues and rates premise alignment;
 * from those two the detection difficulty is derived
 * ------------------------------------------------------------------------- */

// Human labels for the cue categories
var psCategoryLabels = {
    error: "Errors",
    technical_indicator: "Technical indicators",
    visual_presentation: "Visual presentation",
    language_and_content: "Language and content",
    common_tactic: "Common tactics"
}

// Font Awesome icon per cue category
var psCategoryIcons = {
    error: "fa-exclamation-triangle",
    technical_indicator: "fa-cogs",
    visual_presentation: "fa-image",
    language_and_content: "fa-comment-o",
    common_tactic: "fa-bullseye"
}

// Premis alignment options, each with its NIST guideline shown inline
var psPremiseOptions = [
    { value: "high", label: "High", hint: "A significant portion of the audience has matching work responsibilities; the premise is highly plausible or aligns strongly with an audience-relevant event." },
    { value: "medium", label: "Medium", hint: "Plausible but weak context alignment for a large portion of the audience, or moderate alignment for a small portion." },
    { value: "low", label: "Low", hint: "The premise is not relevant or plausible to the target audience." }
]

// Difficulty display metadata
var psDifficultyMeta = {
    very_difficult: { label: "Very difficult", color: "bg-danger" },
    moderately_difficult: { label: "Moderately difficult", color: "bg-warning text-dark" },
    moderately_to_least_difficult: { label: "Moderately to least difficult", color: "bg-warning text-dark" },
    least_difficult: { label: "Least difficult", color: "bg-success" }
}

function psCueBandFor(count) {
    if (count <= 0) return ""
    if (count <= 8) return "few"
    if (count <= 14) return "some"
    return "many"
}

function psDifficultyFor(band, premise) {
    if (!band || !premise) return ""
    var table = {
        few: { high: "very_difficult", medium: "very_difficult", low: "moderately_difficult" },
        some: { high: "very_difficult", medium: "moderately_difficult", low: "moderately_to_least_difficult" },
        many: { high: "moderately_difficult", medium: "moderately_difficult", low: "least_difficult" }
    }
    return (table[band] && table[band][premise]) || ""
}

function psSelectedPremise() {
    return $("input[name='ps_premise']:checked").val() || ""
}

function psGatherCues() {
    var cues = {}
    $(".ps-cue-input").each(function () {
        var key = $(this).data("cue")
        var n = parseInt($(this).val(), 10)
        if (isNaN(n) || n < 0) n = 0
        cues[key] = n
    })
    return cues
}

function renderPremiseOptions(selected) {
    var html = ""
    psPremiseOptions.forEach(function (o) {
        var isSel = o.value === selected
        html +=
            '<label class="ps-premise-option' + (isSel ? " selected" : "") + '" for="ps_premise_' + o.value + '">' +
            '<input type="radio" name="ps_premise" id="ps_premise_' + o.value + '" value="' + o.value + '"' + (isSel ? " checked" : "") + '>' +
            '<span class="ps-premise-head"><i class="fa fa-check-circle ps-check"></i>' + escapeHtml(o.label) + '</span>' +
            '<span class="ps-premise-hint">' + escapeHtml(o.hint) + '</span>' +
            '</label>'
    })
    $("#ps_premise_options").html(html)
}

function renderCueCatalog(catalog, cues) {
    var groups = {}
    var order = []
    ;(catalog || []).forEach(function (cue) {
        if (!groups[cue.category]) {
            groups[cue.category] = []
            order.push(cue.category)
        }
        groups[cue.category].push(cue)
    })
    var html = ""
    order.forEach(function (cat) {
        var icon = psCategoryIcons[cat] || "fa-tag"
        html += '<div class="ps-cue-category">' +
            '<div class="ps-cue-category-head"><i class="fa ' + icon + ' ps-cat-icon"></i>' +
            escapeHtml(psCategoryLabels[cat] || cat) + '</div>'
        groups[cat].forEach(function (cue) {
            var val = (cues && cues[cue.key]) || 0
            var info = cue.hint ?
                ' <i class="fa fa-question-circle-o ps-info" data-bs-toggle="tooltip" title="' + escapeHtml(cue.hint) + '"></i>' : ""
            html +=
                '<div class="ps-cue-row' + (val > 0 ? " counted" : "") + '" data-cue-row="' + escapeHtml(cue.key) + '">' +
                '<span class="ps-cue-name">' + escapeHtml(cue.name) + info + '</span>' +
                '<input type="number" min="0" step="1" class="form-control form-control-sm ps-cue-input" ' +
                'data-cue="' + escapeHtml(cue.key) + '" value="' + val + '">' +
                '</div>'
        })
        html += '</div>'
    })
    $("#ps_cue_catalog").html(html)
}

// psApplyDifficulty paints the three places the verdict shows up: the inline
// pill in the modal's verdict strip, the badge on the toolbar button, and the
// badge in the modal title.
function psApplyDifficulty(difficulty, total, premise) {
    var pill = $("#ps_difficulty_text")
    var btnBadge = $("#ps_difficulty_badge")
    var modalBadge = $("#ps_modal_difficulty_badge")
    if (difficulty && psDifficultyMeta[difficulty]) {
        var meta = psDifficultyMeta[difficulty]
        pill.text(meta.label).attr("class", "badge fs-6 " + meta.color)
        btnBadge.text(meta.label).attr("class", "badge ms-1 " + meta.color).show()
        modalBadge.text(meta.label).attr("class", "badge fs-6 align-middle " + meta.color).show()
    } else {
        if (total && !premise) {
            pill.text("Set premise alignment")
        } else if (!total && premise) {
            pill.text("Count the cues")
        } else {
            pill.text("Not yet rated")
        }
        pill.attr("class", "badge fs-6 bg-secondary")
        btnBadge.hide()
        modalBadge.hide()
    }
}

function updatePhishScaleDerived() {
    var cues = psGatherCues()
    var total = 0
    Object.keys(cues).forEach(function (k) {
        total += cues[k]
        // Reflect counted cues with a subtle row highlight.
        $('[data-cue-row="' + k + '"]').toggleClass("counted", cues[k] > 0)
    })
    var band = psCueBandFor(total)
    var premise = psSelectedPremise()
    var difficulty = psDifficultyFor(band, premise)

    $("#ps_cue_count").text(total)
    $("#ps_cue_band").text(band ? "(" + capitalize(band) + ")" : "")
    $("#ps_premise_value").text(premise ? capitalize(premise) : "—")

    // Keep the premise cards' selected state in sync with the radios.
    $(".ps-premise-option").each(function () {
        $(this).toggleClass("selected", $(this).find("input").is(":checked"))
    })

    psApplyDifficulty(difficulty, total, premise)
}

function renderPhishScale(data) {
    renderPremiseOptions(data.premise_alignment || "")
    renderCueCatalog(data.catalog, data.cues)
    $("#ps_notes").val(data.notes || "")
    if (data.assessed && data.modified_date && !isZeroDate(data.modified_date)) {
        $("#ps_saved_note").text("Last saved " + moment(data.modified_date).fromNow()).show()
    } else {
        $("#ps_saved_note").hide()
    }
    // Auditors (no Save button rendered) get a read-only view.
    if ($("#ps_save_button").length === 0) {
        $("#phishScaleModal").find(".ps-cue-input, input[name='ps_premise'], #ps_notes").prop("disabled", true)
        $(".ps-premise-option").css("cursor", "default")
    }
    // Namespaced so a reload rebinds cleanly instead of stacking handlers.
    $("#phishScaleModal").off("input.ps change.ps")
        .on("input.ps change.ps", ".ps-cue-input", updatePhishScaleDerived)
        .on("change.ps", "input[name='ps_premise']", updatePhishScaleDerived)
    initTooltips()
    updatePhishScaleDerived()
}

function loadPhishScale() {
    api.campaignId.phishScale.get(campaign.id)
        .done(function (data) {
            renderPhishScale(data)
        })
        .fail(function () {
            // Leave the funnel usable even if the assessment can't be loaded.
            $("#phish_scale_button").hide()
        })
}

function savePhishScale() {
    var payload = {
        premise_alignment: psSelectedPremise(),
        notes: $("#ps_notes").val(),
        cues: psGatherCues()
    }
    var btn = $("#ps_save_button")
    btn.prop("disabled", true)
    api.campaignId.phishScale.save(campaign.id, payload)
        .done(function (data) {
            renderPhishScale(data)
            // Feedback stays inside the modal...
            $("#ps_saved_note")
                .html('<span class="text-success"><i class="fa fa-check-circle"></i> Saved.</span> ' +
                    escapeHtml($("#ps_saved_note").text()))
                .show()
        })
        .fail(function (data) {
            var msg = (data.responseJSON && data.responseJSON.message) || "Could not save assessment"
            $("#ps_saved_note")
                .html('<span class="text-danger"><i class="fa fa-exclamation-circle"></i> ' + escapeHtml(msg) + '</span>')
                .show()
        })
        .always(function () {
            btn.prop("disabled", false)
        })
}

$(document).ready(function () {
    // Event handlers are bound here instead of inline onclick attributes,
    // which the Content-Security-Policy does not allow.
    $("#report_button").on("click", openReport)
    $("#export_results_csv").on("click", function (e) {
        e.preventDefault()
        exportAsCSV('results')
    })
    $("#export_events_csv").on("click", function (e) {
        e.preventDefault()
        exportAsCSV('events')
    })
    $("#complete_button").on("click", completeCampaign)
    $("#resend_failed_button").on("click", function () {
        resend_all_failed(campaign.id)
    })
    $("#scrub_button").on("click", scrubCampaign)
    $("#refresh_btn").on("click", function () {
        refresh()
    })
    $("#delete_button").on("click", deleteCampaign)
    $("#ps_save_button").on("click", savePhishScale)
    // Buttons rendered into the results table and its timeline child rows
    $("#resultsTable").on("click", ".replay_button", function () {
        replay($(this).data("idx"))
    })
    $("#resultsTable").on("click", ".resend_button", function () {
        resend_mail($(this).attr("data-rid"), campaign.id)
    })
    $("#resultsTable").on("click", ".report_button", function () {
        report_mail($(this).attr("data-rid"), campaign.id)
    })
    load();

    // Start the polling loop
    setRefresh = setTimeout(refresh, 60000)
})
