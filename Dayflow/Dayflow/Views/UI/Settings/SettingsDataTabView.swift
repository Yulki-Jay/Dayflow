import SwiftUI

struct SettingsDataTabView: View {
  @ObservedObject var viewModel: OtherSettingsViewModel
  @ObservedObject var webDAVViewModel: WebDAVSettingsViewModel
  @ObservedObject private var syncStatus = WebDAVSyncStatus.shared
  @State private var activeExportDatePicker: ExportDatePicker?
  @State private var isReprocessDatePickerExpanded = false
  @State private var peerID = ""
  @State private var peerDay = Date().getDayInfoFor4AMBoundary().startOfDay

  private enum ExportDatePicker {
    case start
    case end
  }

  var body: some View {
    VStack(alignment: .leading, spacing: SettingsStyle.sectionSpacing) {
      webDAVSection
      exportSection
      reprocessSection
    }
  }

  // MARK: - WebDAV

  private var webDAVSection: some View {
    SettingsSection(
      title: String(localized: "WebDAV timeline sync"),
      subtitle: String(localized: "Publish a web-friendly backup that can be read on other devices.")
    ) {
      VStack(alignment: .leading, spacing: 12) {
        webDAVField(
          title: String(localized: "Server URL"),
          placeholder: "https://dav.example.com/remote.php/dav/files/name/",
          text: $webDAVViewModel.serverURL
        )

        HStack(alignment: .top, spacing: 12) {
          webDAVField(
            title: String(localized: "Username"),
            placeholder: String(localized: "WebDAV username"),
            text: $webDAVViewModel.username
          )
          secureWebDAVField(
            title: String(localized: "Password"),
            placeholder: String(localized: "Stored in Keychain"),
            text: $webDAVViewModel.password
          )
        }

        if webDAVViewModel.password.isEmpty {
          SettingsSecondaryButton(
            title: String(localized: "Unlock saved password"),
            systemImage: "key",
            isDisabled: webDAVViewModel.isWorking || syncStatus.isSyncing,
            action: webDAVViewModel.unlockPassword
          )
        }

        webDAVField(
          title: String(localized: "Remote sync folder"),
          placeholder: WebDAVTimelinePreferences.defaultRemotePath,
          text: $webDAVViewModel.remotePath
        )
        Text("Daily layout: YYYY-MM-DD/\(WebDAVTimelinePreferences.snapshotFilename) and YYYY-MM-DD/media/.")
          .font(.custom("Figtree", size: 12))
          .foregroundColor(SettingsStyle.secondary)
          .fixedSize(horizontal: false, vertical: true)

        SettingsRow(
          label: String(localized: "Automatic sync"),
          subtitle: String(localized: "Upload on launch and every 15 minutes"),
          showsDivider: false
        ) {
          SettingsToggle(
            isOn: Binding(
              get: { webDAVViewModel.automaticSync },
              set: { enabled in
                webDAVViewModel.automaticSync = enabled
                webDAVViewModel.persistAutomaticSync()
              }
            )
          )
          .disabled(webDAVViewModel.isWorking || syncStatus.isSyncing)
        }

        SettingsRow(
          label: String(localized: "Sync screenshots and videos"),
          subtitle: String(localized: "Upload recorded screen content and card thumbnails. About 50–100 MB per 8-hour day at default settings."),
          showsDivider: false
        ) {
          SettingsToggle(isOn: Binding(
            get: { webDAVViewModel.includeMedia },
            set: { enabled in
              webDAVViewModel.includeMedia = enabled
              webDAVViewModel.persistAutomaticSync()
            }
          ))
          .disabled(webDAVViewModel.isWorking || syncStatus.isSyncing)
        }

        Text("Changes are saved with Save & test or Sync now. Disabling automatic sync or media uploads takes effect immediately for future syncs.")
          .font(.custom("Figtree", size: 12))
          .foregroundColor(SettingsStyle.secondary)

        Text(
          "Each YYYY-MM-DD folder contains that day's timeline and media, following Dayflow's 4 AM day boundary. Only locally retained recordings can be uploaded; videos spanning days are copied to each day's folder. Existing remote media is kept. Files are not end-to-end encrypted. Use a separate folder for each recording Mac."
        )
        .font(.custom("Figtree", size: 12))
        .foregroundColor(SettingsStyle.secondary)
        .fixedSize(horizontal: false, vertical: true)

        HStack(spacing: 12) {
          SettingsPrimaryButton(
            title: webDAVViewModel.isWorking || syncStatus.isSyncing
              ? String(localized: "Working…") : String(localized: "Sync now"),
            systemImage: webDAVViewModel.isWorking || syncStatus.isSyncing ? nil : "arrow.triangle.2.circlepath",
            isLoading: webDAVViewModel.isWorking || syncStatus.isSyncing,
            isDisabled: !webDAVViewModel.canSubmit,
            action: webDAVViewModel.syncNow
          )
          .accessibilityIdentifier("webdav.sync")

          SettingsSecondaryButton(
            title: String(localized: "Save & test"),
            systemImage: "network",
            isDisabled: !webDAVViewModel.canSubmit,
            action: webDAVViewModel.saveAndTest
          )
          if webDAVViewModel.isWorking || syncStatus.isSyncing {
            SettingsSecondaryButton(
              title: String(localized: "Cancel"), systemImage: "xmark",
              action: webDAVViewModel.cancel
            )
            .accessibilityIdentifier("webdav.cancel")
          }
        }

        DisclosureGroup("Multiple devices") {
          VStack(alignment: .leading, spacing: 10) {
            Text("Each Mac needs its own directory when multiple Macs record. Save and test after switching. Old backups stay in place.")
            Button("Use this Mac’s device directory") { webDAVViewModel.useDeviceDirectory() }
              .disabled(webDAVViewModel.isWorking || syncStatus.isSyncing)
            webDAVField(title: "Read another device", placeholder: "Device UUID, blank for legacy Mac", text: $peerID)
            HStack {
              DatePicker("Timeline day", selection: $peerDay, displayedComponents: .date)
              Button("Load read-only snapshot") {
                let day = Calendar.current.startOfDay(for: peerDay).addingTimeInterval(12 * 3600)
                webDAVViewModel.readPeer(peerID, day: day.getDayInfoFor4AMBoundary().dayString)
              }
              .disabled(!webDAVViewModel.canSubmit)
            }
            if let snapshot = webDAVViewModel.peerSnapshot {
              Text(snapshot.source.timeZone).foregroundStyle(.secondary)
              ForEach(snapshot.activities, id: \.id) { activity in
                VStack(alignment: .leading, spacing: 4) {
                  Text("\(activity.startTime) – \(activity.endTime) · \(activity.category)")
                    .foregroundStyle(.secondary)
                  Text(activity.title).bold()
                  Text(activity.summary)
                }
              }
              ForEach(snapshot.standups, id: \.day) { note in
                if let draft = try? JSONDecoder().decode(DailyStandupDraft.self, from: Data(note.payload.utf8)) {
                  Text(draft.highlightsTitle).bold()
                  ForEach(draft.highlights) { Text($0.text) }
                  Text(draft.tasksTitle).bold()
                  ForEach(draft.tasks) { Text($0.text) }
                  Text(draft.blockersTitle).bold()
                  Text(draft.blockersBody)
                }
              }
            }
          }
          .textSelection(.enabled)
          .font(.system(size: 13))
        }

        if let phase = syncStatus.phase {
          Text(phase)
            .font(.custom("Figtree", size: 12))
            .foregroundColor(SettingsStyle.secondary)
        }
        if let lastSyncAt = syncStatus.lastSyncAt ?? webDAVViewModel.lastSyncAt {
          Text("Last synced \(lastSyncAt.formatted(date: .abbreviated, time: .shortened))")
            .font(.custom("Figtree", size: 12))
            .foregroundColor(SettingsStyle.meta)
        }
        if let message = webDAVViewModel.statusMessage,
          !syncStatus.isSyncing, syncStatus.errorMessage == nil, syncStatus.phase == nil {
          Text(message)
            .font(.custom("Figtree", size: 12))
            .foregroundColor(SettingsStyle.statusGood)
        }
        if let error = syncStatus.errorMessage
          ?? (syncStatus.phase == nil ? webDAVViewModel.errorMessage : nil) {
          Text(error)
            .font(.custom("Figtree", size: 12))
            .foregroundColor(SettingsStyle.destructive)
            .textSelection(.enabled)
        }
      }
    }
  }

  private func webDAVField(
    title: String,
    placeholder: String,
    text: Binding<String>
  ) -> some View {
    VStack(alignment: .leading, spacing: 6) {
      Text(title)
        .font(.custom("Figtree", size: 11))
        .fontWeight(.semibold)
        .textCase(.uppercase)
        .foregroundColor(SettingsStyle.meta)
      TextField(placeholder, text: text)
        .textFieldStyle(.plain)
        .font(.custom("Figtree", size: 13))
        .padding(.horizontal, 11)
        .padding(.vertical, 9)
        .background(webDAVFieldBackground)
    }
    .frame(maxWidth: .infinity, alignment: .leading)
    .disabled(webDAVViewModel.isWorking || syncStatus.isSyncing)
  }

  private func secureWebDAVField(
    title: String,
    placeholder: String,
    text: Binding<String>
  ) -> some View {
    VStack(alignment: .leading, spacing: 6) {
      Text(title)
        .font(.custom("Figtree", size: 11))
        .fontWeight(.semibold)
        .textCase(.uppercase)
        .foregroundColor(SettingsStyle.meta)
      SecureField(placeholder, text: text)
        .textFieldStyle(.plain)
        .font(.custom("Figtree", size: 13))
        .padding(.horizontal, 11)
        .padding(.vertical, 9)
        .background(webDAVFieldBackground)
    }
    .frame(maxWidth: .infinity, alignment: .leading)
    .disabled(webDAVViewModel.isWorking || syncStatus.isSyncing)
  }

  private var webDAVFieldBackground: some View {
    RoundedRectangle(cornerRadius: 7, style: .continuous)
      .fill(SettingsStyle.editorFill)
      .overlay(
        RoundedRectangle(cornerRadius: 7, style: .continuous)
          .stroke(SettingsStyle.editorBorder, lineWidth: 1)
      )
  }

  // MARK: - Export

  private var exportSection: some View {
    let rangeInvalid =
      timelineDisplayDate(from: viewModel.exportStartDate)
      > timelineDisplayDate(from: viewModel.exportEndDate)

    return SettingsSection(
      title: String(localized: "Export your data"),
      subtitle: String(localized: "Move your timeline into tools you already use.")
    ) {
      VStack(alignment: .leading, spacing: 14) {
        HStack(alignment: .center, spacing: 10) {
          datePill(
            label: String(localized: "From"),
            date: viewModel.exportStartDate,
            isExpanded: activeExportDatePicker == .start,
            accessibilityLabel: String(localized: "Export start date"),
            onTap: {
              withAnimation(.easeOut(duration: 0.2)) {
                activeExportDatePicker = activeExportDatePicker == .start ? nil : .start
                isReprocessDatePickerExpanded = false
              }
            }
          )

          Image(systemName: "arrow.right")
            .font(.system(size: 12, weight: .semibold))
            .foregroundColor(SettingsStyle.meta)

          datePill(
            label: String(localized: "To"),
            date: viewModel.exportEndDate,
            isExpanded: activeExportDatePicker == .end,
            accessibilityLabel: String(localized: "Export end date"),
            onTap: {
              withAnimation(.easeOut(duration: 0.2)) {
                activeExportDatePicker = activeExportDatePicker == .end ? nil : .end
                isReprocessDatePickerExpanded = false
              }
            }
          )
        }

        if let activeExportDatePicker {
          inlineCalendar(
            date: exportDateBinding(for: activeExportDatePicker),
            onDateSelected: {
              withAnimation(.easeOut(duration: 0.2)) {
                self.activeExportDatePicker = nil
              }
            }
          )
          .transition(.move(edge: .top).combined(with: .opacity))
        }

        Text(
          "Use Markdown exports to archive in Notion, share with teammates, or paste into ChatGPT / Claude / Gemini for deeper analysis."
        )
        .font(.custom("Figtree", size: 12))
        .foregroundColor(SettingsStyle.secondary)
        .fixedSize(horizontal: false, vertical: true)

        HStack(spacing: 12) {
          SettingsPrimaryButton(
            title: viewModel.isExportingTimelineRange
              ? String(localized: "Exporting…") : String(localized: "Export as Markdown"),
            systemImage: viewModel.isExportingTimelineRange ? nil : "square.and.arrow.down",
            isLoading: viewModel.isExportingTimelineRange,
            isDisabled: rangeInvalid,
            action: viewModel.exportTimelineRange
          )

          if rangeInvalid {
            Text("Start must be on or before end.")
              .font(.custom("Figtree", size: 12))
              .foregroundColor(SettingsStyle.destructive)
          }
        }

        if let message = viewModel.exportStatusMessage {
          Text(message)
            .font(.custom("Figtree", size: 12))
            .foregroundColor(SettingsStyle.statusGood)
        }

        if let error = viewModel.exportErrorMessage {
          Text(error)
            .font(.custom("Figtree", size: 12))
            .foregroundColor(SettingsStyle.destructive)
        }
      }
    }
  }

  // MARK: - Reprocess day

  private var reprocessSection: some View {
    let normalizedDate = timelineDisplayDate(from: viewModel.reprocessDayDate)
    let dayString = DateFormatter.yyyyMMdd.string(from: normalizedDate)

    return SettingsSection(
      title: String(localized: "Reprocess day"),
      subtitle: String(localized: "Re-run analysis for every batch on one timeline day.")
    ) {
      VStack(alignment: .leading, spacing: 14) {
        datePill(
          label: String(localized: "Day"),
          date: viewModel.reprocessDayDate,
          isExpanded: isReprocessDatePickerExpanded,
          accessibilityLabel: String(localized: "Reprocess day"),
          disabled: viewModel.isReprocessingDay,
          onTap: {
            withAnimation(.easeOut(duration: 0.2)) {
              isReprocessDatePickerExpanded.toggle()
              activeExportDatePicker = nil
            }
          }
        )

        if isReprocessDatePickerExpanded {
          inlineCalendar(
            date: $viewModel.reprocessDayDate,
            disabled: viewModel.isReprocessingDay,
            onDateSelected: {
              withAnimation(.easeOut(duration: 0.2)) {
                isReprocessDatePickerExpanded = false
              }
            }
          )
          .transition(.move(edge: .top).combined(with: .opacity))
        }

        Text(dayString)
          .font(.custom("Figtree", size: 12))
          .foregroundColor(SettingsStyle.meta)

        VStack(alignment: .leading, spacing: 4) {
          Text(
            "Clears existing cards and observations for that day, then runs analysis again from the original recordings."
          )
          .font(.custom("Figtree", size: 12))
          .foregroundColor(SettingsStyle.secondary)
          .fixedSize(horizontal: false, vertical: true)

          Text("Heads up: this can consume a large number of API calls.")
            .font(.custom("Figtree", size: 12))
            .fontWeight(.semibold)
            .foregroundColor(SettingsStyle.text)
        }

        HStack(spacing: 12) {
          SettingsPrimaryButton(
            title: viewModel.isReprocessingDay
              ? String(localized: "Reprocessing…") : String(localized: "Reprocess day"),
            systemImage: viewModel.isReprocessingDay ? nil : "arrow.clockwise",
            isLoading: viewModel.isReprocessingDay,
            action: { viewModel.showReprocessDayConfirm = true }
          )

          if let status = viewModel.reprocessStatusMessage {
            Text(status)
              .font(.custom("Figtree", size: 12))
              .foregroundColor(SettingsStyle.secondary)
          }
        }

        if let error = viewModel.reprocessErrorMessage {
          Text(error)
            .font(.custom("Figtree", size: 12))
            .foregroundColor(SettingsStyle.destructive)
        }
      }
      .alert("Reprocess day?", isPresented: $viewModel.showReprocessDayConfirm) {
        Button("Cancel", role: .cancel) {}
        Button("Reprocess", role: .destructive) { viewModel.reprocessSelectedDay() }
      } message: {
        Text(
          "This will delete existing timeline cards for \(dayString) and re-run analysis. It can consume many API calls."
        )
      }
    }
  }

  // MARK: - Date pill
  //
  // A small label+date button that opens the inline calendar. Visually
  // aligned with SettingsSecondaryButton but with a top-label for form
  // clarity. One style, used for all date inputs.

  private func datePill(
    label: String,
    date: Date,
    isExpanded: Bool,
    accessibilityLabel: String,
    disabled: Bool = false,
    onTap: @escaping () -> Void
  ) -> some View {
    VStack(alignment: .leading, spacing: 6) {
      Text(label)
        .font(.custom("Figtree", size: 11))
        .fontWeight(.semibold)
        .textCase(.uppercase)
        .foregroundColor(SettingsStyle.meta)

      Button {
        guard !disabled else { return }
        onTap()
      } label: {
        HStack(spacing: 8) {
          Text(formattedTimelineDate(date))
            .font(.custom("Figtree", size: 13))
            .fontWeight(.semibold)
            .foregroundColor(SettingsStyle.ink.opacity(disabled ? 0.4 : 1))

          Image(systemName: isExpanded ? "chevron.up" : "chevron.down")
            .font(.system(size: 10, weight: .semibold))
            .foregroundColor(SettingsStyle.ink.opacity(disabled ? 0.4 : 0.65))
        }
        .padding(.horizontal, 12)
        .padding(.vertical, 8)
        .frame(minWidth: 170, alignment: .leading)
        .background(
          RoundedRectangle(cornerRadius: 7, style: .continuous)
            .fill(Color.black.opacity(disabled ? 0.02 : 0.05))
        )
      }
      .buttonStyle(.plain)
      .disabled(disabled)
      .pointingHandCursor()
      .accessibilityLabel(Text(accessibilityLabel))
    }
  }

  // MARK: - Inline calendar
  //
  // Shown as an expanded panel underneath a date pill. Keeps its own
  // surface (white fill + hairline black stroke) because it's an input
  // widget, not a section container — like any dropdown menu.

  private func inlineCalendar(
    date: Binding<Date>,
    disabled: Bool = false,
    onDateSelected: @escaping () -> Void
  ) -> some View {
    DayflowCalendarGrid(selectedDate: date, onDateSelected: onDateSelected)
      .disabled(disabled)
      .opacity(disabled ? 0.7 : 1)
  }

  // MARK: - Helpers

  private func formattedTimelineDate(_ date: Date) -> String {
    Self.dateLabelFormatter.string(from: timelineDisplayDate(from: date))
  }

  private func exportDateBinding(for picker: ExportDatePicker) -> Binding<Date> {
    switch picker {
    case .start: return $viewModel.exportStartDate
    case .end: return $viewModel.exportEndDate
    }
  }

  private static let dateLabelFormatter: DateFormatter = {
    let formatter = DateFormatter()
    formatter.setLocalizedDateFormatFromTemplate("MMM d, yyyy")
    return formatter
  }()
}

// MARK: - Custom calendar grid

private struct DayflowCalendarGrid: View {
  @Binding var selectedDate: Date
  var onDateSelected: () -> Void

  @State private var displayedMonth: Date = Date()

  private let calendar = Calendar.current
  private let columns = Array(repeating: GridItem(.flexible(), spacing: 2), count: 7)

  var body: some View {
    VStack(spacing: 12) {
      monthHeader
      weekdayLabels
      dayGrid
    }
    .padding(14)
    .frame(maxWidth: 290, alignment: .leading)
    .background(
      RoundedRectangle(cornerRadius: 10, style: .continuous)
        .fill(SettingsStyle.editorFill)
        .overlay(
          RoundedRectangle(cornerRadius: 10, style: .continuous)
            .stroke(SettingsStyle.editorBorder, lineWidth: 1)
        )
    )
    .onAppear {
      displayedMonth =
        calendar.date(
          from: calendar.dateComponents([.year, .month], from: selectedDate)
        ) ?? selectedDate
    }
  }

  private var monthHeader: some View {
    HStack {
      Text(monthYearString)
        .font(.custom("Figtree", size: 14))
        .fontWeight(.semibold)
        .foregroundColor(SettingsStyle.text)

      Spacer()

      HStack(spacing: 2) {
        Button {
          changeMonth(by: -1)
        } label: {
          Image(systemName: "chevron.left")
            .font(.system(size: 12, weight: .semibold))
            .foregroundColor(SettingsStyle.ink)
            .frame(width: 24, height: 24)
            .background(
              RoundedRectangle(cornerRadius: 6)
                .fill(SettingsStyle.subtleFill)
            )
        }
        .buttonStyle(.plain)
        .pointingHandCursor()

        Button {
          changeMonth(by: 1)
        } label: {
          Image(systemName: "chevron.right")
            .font(.system(size: 12, weight: .semibold))
            .foregroundColor(SettingsStyle.ink)
            .frame(width: 24, height: 24)
            .background(
              RoundedRectangle(cornerRadius: 6)
                .fill(SettingsStyle.subtleFill)
            )
        }
        .buttonStyle(.plain)
        .pointingHandCursor()
      }
    }
  }

  private var weekdayLabels: some View {
    let symbols = calendar.veryShortWeekdaySymbols
    let firstWeekday = calendar.firstWeekday
    let ordered = Array(symbols[(firstWeekday - 1)...]) + Array(symbols[..<(firstWeekday - 1)])

    return LazyVGrid(columns: columns, spacing: 2) {
      ForEach(ordered.indices, id: \.self) { index in
        Text(ordered[index])
          .font(.custom("Figtree", size: 11))
          .fontWeight(.medium)
          .foregroundColor(SettingsStyle.meta)
          .frame(maxWidth: .infinity)
          .frame(height: 22)
      }
    }
  }

  private var dayGrid: some View {
    let firstOfMonth = calendar.date(
      from: calendar.dateComponents([.year, .month], from: displayedMonth)
    )!
    let daysInMonth = calendar.range(of: .day, in: .month, for: firstOfMonth)!.count
    let weekday = calendar.component(.weekday, from: firstOfMonth)
    let offset = (weekday - calendar.firstWeekday + 7) % 7

    return LazyVGrid(columns: columns, spacing: 2) {
      ForEach(0..<offset, id: \.self) { _ in
        Color.clear.frame(height: 30)
      }

      ForEach(1...daysInMonth, id: \.self) { day in
        let date = makeDate(
          year: calendar.component(.year, from: firstOfMonth),
          month: calendar.component(.month, from: firstOfMonth),
          day: day)
        let isSelected = date.map { calendar.isDate($0, inSameDayAs: selectedDate) } ?? false
        let isToday = date.map { calendar.isDateInToday($0) } ?? false

        Button {
          if let date {
            selectedDate = date
            onDateSelected()
          }
        } label: {
          Text("\(day)")
            .font(.custom("Figtree", size: 13))
            .fontWeight(isSelected ? .bold : (isToday ? .semibold : .regular))
            .foregroundColor(
              isSelected ? .white : (isToday ? SettingsStyle.ink : SettingsStyle.text)
            )
            .frame(maxWidth: .infinity)
            .frame(height: 30)
            .background {
              if isSelected {
                Circle().fill(SettingsStyle.primaryButtonFill).frame(width: 28, height: 28)
              } else if isToday {
                Circle()
                  .stroke(SettingsStyle.ink.opacity(0.35), lineWidth: 1.2)
                  .frame(width: 28, height: 28)
              }
            }
        }
        .buttonStyle(.plain)
        .pointingHandCursor()
      }
    }
  }

  private var monthYearString: String {
    let formatter = DateFormatter()
    formatter.setLocalizedDateFormatFromTemplate("yMMMM")
    return formatter.string(from: displayedMonth)
  }

  private func changeMonth(by value: Int) {
    var components = calendar.dateComponents([.year, .month], from: displayedMonth)
    components.month = (components.month ?? 1) + value
    displayedMonth = calendar.date(from: components) ?? displayedMonth
  }

  private func makeDate(year: Int, month: Int, day: Int) -> Date? {
    calendar.date(from: DateComponents(year: year, month: month, day: day))
  }
}
