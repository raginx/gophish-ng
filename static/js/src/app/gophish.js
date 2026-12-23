// Server-rendered page data (see the #page-data block in base.html and
// campaign_report.html). It is delivered as JSON instead of an inline script
// so the Content-Security-Policy can forbid inline scripts entirely.
var pageData = (function () {
    var el = document.getElementById("page-data")
    return el ? JSON.parse(el.textContent) : {}
})()
var user = pageData.user
var csrf_token = pageData.csrf_token

// flashHtml builds an alert box for the flash helpers below. The message is
// always treated as plain text and escaped, so callers must not pass HTML.
function flashHtml(kind, icon, message) {
    return "<div style=\"text-align:center\" class=\"alert alert-" + kind + "\">" +
        "<i class=\"fa fa-" + icon + "\"></i> " + escapeHtml(message) + "</div>"
}

function errorFlash(message) {
    $("#flashes").empty().append(flashHtml("danger", "exclamation-circle", message))
}

function successFlash(message) {
    $("#flashes").empty().append(flashHtml("success", "check-circle", message))
}

// Fade message after n seconds
function errorFlashFade(message, fade) {
    errorFlash(message)
    setTimeout(function () {
        $("#flashes").empty()
    }, fade * 1000);
}

// Fade message after n seconds
function successFlashFade(message, fade) {
    successFlash(message)
    setTimeout(function () {
        $("#flashes").empty()
    }, fade * 1000);
}

function modalError(message) {
    $("#modal\\.flashes").empty().append(flashHtml("danger", "exclamation-circle", message))
}

function query(endpoint, method, data, async) {
    return $.ajax({
        url: "/api" + endpoint,
        async: async,
        method: method,
        data: JSON.stringify(data),
        dataType: "json",
        contentType: "application/json",
        beforeSend: function (xhr) {
            xhr.setRequestHeader('Authorization', 'Bearer ' + user.api_key);
        }
    })
}

var htmlEscapes = {
    "&": "&amp;",
    "<": "&lt;",
    ">": "&gt;",
    '"': "&quot;",
    "'": "&#39;"
}

// escapeHtml encodes text for use in HTML element content and in quoted
// attribute values (both single and double quotes are encoded).
function escapeHtml(text) {
    if (text === undefined || text === null) {
        return ""
    }
    return String(text).replace(/[&<>"']/g, function (c) {
        return htmlEscapes[c]
    })
}
window.escapeHtml = escapeHtml

/**
 * canModifyObjects reports whether the current account holds the
 * modify_objects permission, as rendered into the user object by base.html.
 *
 * This is used to hide controls a read-only account (the auditor role) cannot
 * use. It is a convenience for the UI only - the API applies the same check
 * server-side in the EnforceViewOnly middleware, so hiding a button is never
 * what actually prevents a write.
 */
function canModifyObjects() {
    return typeof user !== "undefined" && user.modify_objects
}
window.canModifyObjects = canModifyObjects

// Bootstrap 5 dropped the jQuery plugin API ($(...).tooltip()/.modal()/.tab()) -
// these wrap the vanilla bootstrap.* API for the handful of call patterns used
// across the app.
function initTooltips() {
    document.querySelectorAll('[data-bs-toggle="tooltip"]').forEach(function (el) {
        bootstrap.Tooltip.getOrCreateInstance(el)
    })
}
window.initTooltips = initTooltips

// toggleSelectAll checks/unchecks every checkbox matching `selector` to
// match the state of the header checkbox `header`, and fires "change" so
// listeners bound to the individual checkboxes (e.g. an Export button's
// enabled state) stay in sync.
function toggleSelectAll(header, selector) {
    $(selector).prop("checked", $(header).prop("checked")).trigger("change")
}
window.toggleSelectAll = toggleSelectAll

// downloadJSON triggers a browser download of `data` as a pretty-printed
// JSON file, mirroring the Blob-based CSV export pattern used elsewhere.
function downloadJSON(data, filename) {
    var blob = new Blob([JSON.stringify(data, null, 2)], {
        type: "application/json"
    });
    if (navigator.msSaveBlob) {
        navigator.msSaveBlob(blob, filename);
        return
    }
    var url = window.URL.createObjectURL(blob);
    var link = document.createElement("a");
    link.href = url;
    link.setAttribute("download", filename);
    document.body.appendChild(link);
    link.click();
    document.body.removeChild(link);
}
window.downloadJSON = downloadJSON

function hideModal(selector) {
    var el = document.querySelector(selector || "#modal")
    var modal = el && bootstrap.Modal.getInstance(el)
    if (modal) {
        modal.hide()
    }
}
window.hideModal = hideModal

// openItemFromQuery opens the edit modal for the item whose id matches the
// page's `?id=` query param, e.g. when arriving via a deep link from
// another page
function openItemFromQuery(items, editFn) {
    var id = new URLSearchParams(window.location.search).get("id")
    if (!id) {
        return
    }
    var idx = items.findIndex(function (item) {
        return String(item.id) === id
    })
    if (idx === -1) {
        return
    }
    editFn(idx)
    var el = document.querySelector("#modal")
    if (el) {
        bootstrap.Modal.getOrCreateInstance(el).show()
    }
}
window.openItemFromQuery = openItemFromQuery

function showTab(selector) {
    var el = document.querySelector(selector)
    if (el) {
        bootstrap.Tab.getOrCreateInstance(el).show()
    }
}
window.showTab = showTab

// unescapeHtml decodes HTML entities. It parses into an inert document so
// that markup in the input can never run scripts or load resources.
function unescapeHtml(html) {
    return new DOMParser().parseFromString(String(html), "text/html").documentElement.textContent
}

/**
 * 
 * @param {string} string - The input string to capitalize
 * 
 */
var capitalize = function (string) {
    return string.charAt(0).toUpperCase() + string.slice(1);
}

/*
Define our API Endpoints
*/
var api = {
    // campaigns contains the endpoints for /campaigns
    campaigns: {
        // get() - Queries the API for GET /campaigns
        get: function () {
            return query("/campaigns/", "GET", {}, false)
        },
        // post() - Posts a campaign to POST /campaigns
        post: function (data) {
            return query("/campaigns/", "POST", data, false)
        },
        // summary() - Queries the API for GET /campaigns/summary
        summary: function () {
            return query("/campaigns/summary", "GET", {}, false)
        }
    },
    // campaignId contains the endpoints for /campaigns/:id
    campaignId: {
        // get() - Queries the API for GET /campaigns/:id
        get: function (id) {
            return query("/campaigns/" + id, "GET", {}, true)
        },
        // delete() - Deletes a campaign at DELETE /campaigns/:id
        delete: function (id) {
            return query("/campaigns/" + id, "DELETE", {}, false)
        },
        // results() - Queries the API for GET /campaigns/:id/results
        results: function (id) {
            return query("/campaigns/" + id + "/results", "GET", {}, true)
        },
        // complete() - Completes a campaign at POST /campaigns/:id/complete
        complete: function (id) {
            return query("/campaigns/" + id + "/complete", "POST", {}, true)
        },
        // scrub() - Anonymizes a campaign at POST /campaigns/:id/scrub
        scrub: function (id) {
            return query("/campaigns/" + id + "/scrub", "POST", {}, true)
        },
        // report() - Marks a result as reported at PUT /campaigns/:id/results/:rid/report
        report: function (id, rid, reportedDate) {
            return query("/campaigns/" + id + "/results/" + rid + "/report", "PUT", { reported_date: reportedDate }, false)
        },
        // resend() - Resends a single failed result at PUT /campaigns/:id/results/:rid/resend
        resend: function (id, rid) {
            return query("/campaigns/" + id + "/results/" + rid + "/resend", "PUT", {}, false)
        },
        // resendFailed() - Resends every failed result at PUT /campaigns/:id/resend
        resendFailed: function (id) {
            return query("/campaigns/" + id + "/resend", "PUT", {}, false)
        },
        // summary() - Queries the API for GET /campaigns/summary
        summary: function (id) {
            return query("/campaigns/" + id + "/summary", "GET", {}, true)
        },
        // reportData() - Queries the aggregated, PII-free report at
        // GET /campaigns/:id/report (funnel counts, rates, timing, timeline).
        reportData: function (id) {
            return query("/campaigns/" + id + "/report", "GET", {}, true)
        },
        // phishScale contains the endpoints for /campaigns/:id/phishscale,
        // the NIST Phish Scale assessment
        phishScale: {
            // get() - Queries the current assessment
            get: function (id) {
                return query("/campaigns/" + id + "/phishscale", "GET", {}, true)
            },
            // save() Upserts the assessment at PUT /campaigns/:id/phishscale
            save: function (id, data) {
                return query("/campaigns/" + id + "/phishscale", "PUT", data, false)
            }
        }
    },
    // groups contains the endpoints for /groups
    groups: {
        // get() - Queries the API for GET /groups
        get: function () {
            return query("/groups/", "GET", {}, false)
        },
        // post() - Posts a group to POST /groups
        post: function (group) {
            return query("/groups/", "POST", group, false)
        },
        // summary() - Queries the API for GET /groups/summary
        summary: function () {
            return query("/groups/summary", "GET", {}, true)
        }
    },
    // groupId contains the endpoints for /groups/:id
    groupId: {
        // get() - Queries the API for GET /groups/:id
        get: function (id) {
            return query("/groups/" + id, "GET", {}, false)
        },
        // put() - Puts a group to PUT /groups/:id
        put: function (group) {
            return query("/groups/" + group.id, "PUT", group, false)
        },
        // delete() - Deletes a group at DELETE /groups/:id
        delete: function (id) {
            return query("/groups/" + id, "DELETE", {}, false)
        }
    },
    // templates contains the endpoints for /templates
    templates: {
        // get() - Queries the API for GET /templates
        get: function () {
            return query("/templates/", "GET", {}, false)
        },
        // post() - Posts a template to POST /templates
        post: function (template) {
            return query("/templates/", "POST", template, false)
        }
    },
    // templateId contains the endpoints for /templates/:id
    templateId: {
        // get() - Queries the API for GET /templates/:id
        get: function (id) {
            return query("/templates/" + id, "GET", {}, false)
        },
        // put() - Puts a template to PUT /templates/:id
        put: function (template) {
            return query("/templates/" + template.id, "PUT", template, false)
        },
        // delete() - Deletes a template at DELETE /templates/:id
        delete: function (id) {
            return query("/templates/" + id, "DELETE", {}, false)
        }
    },
    // pages contains the endpoints for /pages
    pages: {
        // get() - Queries the API for GET /pages
        get: function () {
            return query("/pages/", "GET", {}, false)
        },
        // post() - Posts a page to POST /pages
        post: function (page) {
            return query("/pages/", "POST", page, false)
        }
    },
    // pageId contains the endpoints for /pages/:id
    pageId: {
        // get() - Queries the API for GET /pages/:id
        get: function (id) {
            return query("/pages/" + id, "GET", {}, false)
        },
        // put() - Puts a page to PUT /pages/:id
        put: function (page) {
            return query("/pages/" + page.id, "PUT", page, false)
        },
        // delete() - Deletes a page at DELETE /pages/:id
        delete: function (id) {
            return query("/pages/" + id, "DELETE", {}, false)
        }
    },
    // SMTP contains the endpoints for /smtp
    SMTP: {
        // get() - Queries the API for GET /smtp
        get: function () {
            return query("/smtp/", "GET", {}, false)
        },
        // post() - Posts a SMTP to POST /smtp
        post: function (smtp) {
            return query("/smtp/", "POST", smtp, false)
        }
    },
    // SMTPId contains the endpoints for /smtp/:id
    SMTPId: {
        // get() - Queries the API for GET /smtp/:id
        get: function (id) {
            return query("/smtp/" + id, "GET", {}, false)
        },
        // put() - Puts a SMTP to PUT /smtp/:id
        put: function (smtp) {
            return query("/smtp/" + smtp.id, "PUT", smtp, false)
        },
        // delete() - Deletes a SMTP at DELETE /smtp/:id
        delete: function (id) {
            return query("/smtp/" + id, "DELETE", {}, false)
        }
    },
    // tags contains the endpoints for /tags
    tags: {
        // get() - Queries the API for GET /tags
        get: function () {
            return query("/tags/", "GET", {}, false)
        },
        // post() - Posts a tag to POST /tags
        post: function (tag) {
            return query("/tags/", "POST", tag, false)
        }
    },
    // tagId contains the endpoints for /tags/:id
    tagId: {
        // put() - Puts a tag to PUT /tags/:id
        put: function (tag) {
            return query("/tags/" + tag.id, "PUT", tag, false)
        },
        // delete() - Deletes a tag at DELETE /tags/:id
        delete: function (id) {
            return query("/tags/" + id, "DELETE", {}, false)
        }
    },
    // IMAP containts the endpoints for /imap/
    IMAP: {
        get: function() {
            return query("/imap/", "GET", {}, !1)
        },
        post: function(e) {
            return query("/imap/", "POST", e, !1)
        },
        validate: function(e) {
            return query("/imap/validate", "POST", e, true)
        }
    },
    // teams contains the endpoints for /teams
    teams: {
        // get() - Queries the API for GET /teams
        get: function () {
            return query("/teams/", "GET", {}, true)
        },
        // post() - Posts a team to POST /teams
        post: function (team) {
            return query("/teams/", "POST", team, true)
        }
    },
    // users contains the endpoints for /users
    users: {
        // get() - Queries the API for GET /users
        get: function () {
            return query("/users/", "GET", {}, true)
        },
        // post() - Posts a user to POST /users
        post: function (user) {
            return query("/users/", "POST", user, true)
        }
    },
    // userId contains the endpoints for /users/:id
    userId: {
        // get() - Queries the API for GET /users/:id
        get: function (id) {
            return query("/users/" + id, "GET", {}, true)
        },
        // put() - Puts a user to PUT /users/:id
        put: function (user) {
            return query("/users/" + user.id, "PUT", user, true)
        },
        // delete() - Deletes a user at DELETE /users/:id
        delete: function (id) {
            return query("/users/" + id, "DELETE", {}, true)
        }
    },
    webhooks: {
        get: function() {
            return query("/webhooks/", "GET", {}, false)
        },
        post: function(webhook) {
            return query("/webhooks/", "POST", webhook, false)
        },
    },
    webhookId: {
        get: function(id) {
            return query("/webhooks/" + id, "GET", {}, false)
        },
        put: function(webhook) {
            return query("/webhooks/" + webhook.id, "PUT", webhook, true)
        },
        delete: function(id) {
            return query("/webhooks/" + id, "DELETE", {}, false)
        },
        ping: function(id) {
            return query("/webhooks/" + id + "/validate", "POST", {}, true)
        },
    },
    // ldapConnections contains the endpoints for /ldap/connections
    ldapConnections: {
        get: function() {
            return query("/ldap/connections/", "GET", {}, false)
        },
        post: function(connection) {
            return query("/ldap/connections/", "POST", connection, false)
        },
    },
    // ldapConnectionId contains the endpoints for /ldap/connections/:id
    ldapConnectionId: {
        get: function(id) {
            return query("/ldap/connections/" + id, "GET", {}, false)
        },
        put: function(connection) {
            return query("/ldap/connections/" + connection.id, "PUT", connection, false)
        },
        delete: function(id) {
            return query("/ldap/connections/" + id, "DELETE", {}, false)
        },
        test: function(id) {
            return query("/ldap/connections/" + id + "/test", "POST", {}, true)
        },
        // groups() - Bounded Active Directory group search on the stored
        // connection, for selecting the group a managed Gophish group
        // synchronizes from. GET /ldap/connections/:id/groups?q=<text>.
        // Returns [{name, dn, directory_id}] - never members.
        groups: function(id, q) {
            var path = "/ldap/connections/" + id + "/groups"
            if (q) {
                path += "?q=" + encodeURIComponent(q)
            }
            return query(path, "GET", {}, true)
        },
    },
    // ldapConnectionsSummary is the object-tier (modify_objects) connection
    // picker for the Groups UI: id/name/base_dn only, no credentials or
    // security configuration. Distinct from the modify_system ldapConnections
    // administrative API above.
    ldapConnectionsSummary: {
        get: function() {
            return query("/ldap/connections/summary", "GET", {}, true)
        },
    },
    // ldapSyncs contains the endpoints for /ldap/syncs (LDAP group-sync
    // mappings). All object-tier (modify_objects).
    ldapSyncs: {
        // get() - lists mappings for the team. Pass a groupId to fetch only
        // the mapping (if any) for that group: GET /ldap/syncs/?group_id=:id.
        get: function(groupId) {
            var path = "/ldap/syncs/"
            if (groupId) {
                path += "?group_id=" + encodeURIComponent(groupId)
            }
            return query(path, "GET", {}, true)
        },
        post: function(sync) {
            return query("/ldap/syncs/", "POST", sync, true)
        },
    },
    // ldapSyncId contains the endpoints for /ldap/syncs/:id
    ldapSyncId: {
        get: function(id) {
            return query("/ldap/syncs/" + id, "GET", {}, true)
        },
        put: function(sync) {
            return query("/ldap/syncs/" + sync.id, "PUT", sync, true)
        },
        delete: function(id) {
            return query("/ldap/syncs/" + id, "DELETE", {}, true)
        },
        // sync() - triggers a synchronous Sync Now:
        // POST /ldap/syncs/:id/sync (returns added/updated/removed counts).
        sync: function(id) {
            return query("/ldap/syncs/" + id + "/sync", "POST", {}, true)
        },
    },
    // import handles all of the "import" functions in the api
    import_email: function (req) {
        return query("/import/email", "POST", req, false)
    },
    // clone_site handles importing a site by url
    clone_site: function (req) {
        return query("/import/site", "POST", req, false)
    },
    // send_test_email sends an email to the specified email address
    send_test_email: function (req) {
        return query("/util/send_test_email", "POST", req, true)
    },
    // content_pack_export bundles the given templates/pages into a Content Pack
    content_pack_export: function (req) {
        return query("/content-packs/export", "POST", req, false)
    },
    // content_pack_import creates templates/pages from a Content Pack
    content_pack_import: function (req) {
        return query("/content-packs/import", "POST", req, false)
    },
    reset: function () {
        return query("/reset", "POST", {}, true)
    }
}
window.api = api

// Register our moment.js datatables listeners
$(document).ready(function () {
    // Setup nav highlighting
    var path = location.pathname;
    $('.nav-sidebar li').each(function () {
        var $this = $(this);
        // if the current path is like this link, make it active
        if ($this.find("a").attr('href') === path) {
            $this.addClass('active');
        }
    })
    $.fn.dataTable.moment('MMM D, YYYY h:mm a');
    // Setup tooltips
    initTooltips()
});