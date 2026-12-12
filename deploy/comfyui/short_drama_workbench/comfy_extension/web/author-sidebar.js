import { app } from "/scripts/app.js"
const workspaceTitle = "创作台"

const toolbarSelector = '[data-testid="side-toolbar"]'
const topGroupSelector = '[data-testid="sidebar-top-group"]'
const templatesSelector = ".templates-tab-button"
const helpSelector = '[data-testid="help-center-button"]'
const nativeButtonMarkers = new Set(["templates-tab-button", "comfy-help-center-btn"])
app.registerExtension({
  name: "shortDrama.authorSidebar",
  setup() {
    const button = document.createElement("button")
    button.id = "sd-workspace-launch"
    button.type = "button"
    button.title = workspaceTitle
    button.setAttribute("aria-label", workspaceTitle)

    const content = document.createElement("div")
    const icon = document.createElement("i")
    icon.className = "pi pi-video side-bar-button-icon"
    icon.setAttribute("aria-hidden", "true")
    const label = document.createElement("span")
    label.textContent = workspaceTitle
    content.append(icon, label)
    button.append(content)

    button.addEventListener("click", () => {
      const studio = new URL("/proxy/13030/", location.origin)
      const chenyu = location.hostname.match(/^([a-f0-9]{32})88(\.[a-z0-9-]+\.chenyu\.cn)$/i)
      if (chenyu) studio.hostname = chenyu[1] + "89" + chenyu[2]
      if (["127.0.0.1", "localhost"].includes(location.hostname)) {
        studio.port = "13030"
        studio.pathname = "/"
      }
      window.open(studio.href, "_blank", "noopener,noreferrer")
    })

    function mount() {
      const toolbar = document.querySelector(toolbarSelector)
      const templates = toolbar?.querySelector(templatesSelector)
      const topGroup = toolbar?.querySelector(topGroupSelector) ?? templates?.closest(".sidebar-item-group")
      const help = toolbar?.querySelector(helpSelector)
      const nativeButton = templates ?? topGroup?.querySelector("button.side-bar-button") ?? help
      if (!nativeButton?.firstElementChild) return
      const buttonClass = ["sd-workspace-launch", ...[...nativeButton.classList]
        .filter((className) => !nativeButtonMarkers.has(className))].join(" ")
      if (button.className !== buttonClass) button.className = buttonClass
      const contentClass = nativeButton.firstElementChild.className
      if (content.className !== contentClass) content.className = contentClass

      const templatesEntry = templates?.parentElement === topGroup ? templates : templates?.parentElement
      if (templatesEntry && templatesEntry.parentElement === topGroup) {
        if (templatesEntry.nextElementSibling !== button) templatesEntry.after(button)
      } else if (topGroup) {
        if (button.parentElement !== topGroup) topGroup.append(button)
      } else if (help && help.previousElementSibling !== button) {
        help.before(button)
      }
    }

    // The frontend may recreate the sidebar when users switch views.
    new MutationObserver(mount).observe(document.body, {childList: true, subtree: true})
    mount()
  },
})
