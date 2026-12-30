using System.Diagnostics;
using System.Net.NetworkInformation;
using System.Net.Sockets;
using System.Text;
using System.Text.Json;
using Microsoft.UI.Xaml;
using Relay.App.Services;
using Windows.Storage.Pickers;

namespace Relay.App;

public sealed partial class MainWindow
{
    private sealed record TvKeys(string ServerPublic, string ClientPrivate);
    private sealed record TvAddress(string Name, string Address)
    {
        public override string ToString() => $"{Name} ({Address})";
    }

    private volatile bool _tvOpen;
    internal bool TvSessionOpen => _tvOpen;
    private Process? _tvHost;
    private TvKeys? _tvKeys;
    private bool _tvStopping;
    private bool _tvSaving;
    private string _tvMessage = "TvStarting";

    private void RenderTv()
    {
        TvMessage.Text = Strings.Get(_tvMessage);
        TvNetwork.Visibility = Show(_tvKeys != null);
        TvSave.Visibility = Show(_tvKeys != null);
        TvSave.IsEnabled = _tvKeys != null && !_tvSaving;
        TvStop.IsEnabled = !_tvStopping;
        TvStop.Content = Strings.Get(_tvHost == null ? "Dismiss" : "TvStop");
    }

    private async void OnTvStart(object sender, RoutedEventArgs e)
    {
        if (!CanConnect || _tvOpen) return;
        _tvOpen = true;
        _tvMessage = "TvStarting";
        Render();
        using var host = new Process
        {
            StartInfo = new ProcessStartInfo(AppController.TunnelExecutablePath, "-share-tv")
            {
                UseShellExecute = false, CreateNoWindow = true,
                RedirectStandardInput = true, RedirectStandardOutput = true,
            }
        };
        try
        {
            var addresses = NetworkInterface.GetAllNetworkInterfaces()
                .Where(n => n.OperationalStatus == OperationalStatus.Up &&
                    n.NetworkInterfaceType is NetworkInterfaceType.Ethernet or NetworkInterfaceType.Wireless80211)
                .SelectMany(n => n.GetIPProperties().UnicastAddresses
                    .Where(a => a.Address.AddressFamily == AddressFamily.InterNetwork)
                    .Select(a => new TvAddress(n.Name, a.Address.ToString())))
                .ToList();
            if (addresses.Count == 0)
            {
                _tvMessage = "TvNoNetwork";
                return;
            }
            TvNetwork.ItemsSource = addresses;
            TvNetwork.SelectedIndex = 0;
            host.Start();
            _tvHost = host;
            var line = await host.StandardOutput.ReadLineAsync().WaitAsync(TimeSpan.FromSeconds(15));
            if (_tvStopping) return;
            var keys = JsonSerializer.Deserialize<TvKeys>(line ?? "");
            if (keys == null || Convert.FromBase64String(keys.ClientPrivate).Length != 32 ||
                Convert.FromBase64String(keys.ServerPublic).Length != 32) throw new InvalidDataException();
            _tvKeys = keys;
            _tvMessage = "TvReady";
            Render();
            await host.WaitForExitAsync();
            _tvMessage = "TvStartFailed";
        }
        catch (Exception)
        {
            _tvMessage = "TvStartFailed";
        }
        finally
        {
            if (_tvHost == host)
            {
                host.StandardInput.Close();
                if (!host.HasExited)
                {
                    try { await host.WaitForExitAsync().WaitAsync(TimeSpan.FromSeconds(3)); }
                    catch (TimeoutException) { if (!host.HasExited) host.Kill(); }
                }
                _tvHost = null;
            }
            _tvKeys = null;
            if (_tvStopping) _tvOpen = false;
            _tvStopping = false;
            Render();
        }
    }

    private void OnTvStop(object sender, RoutedEventArgs e)
    {
        StopTvSharing();
    }

    internal void StopTvSharing()
    {
        if (!_tvOpen) return;
        _tvStopping = _tvHost != null;
        _tvOpen = _tvStopping;
        _tvKeys = null;
        _tvHost?.StandardInput.Close();
        Render();
    }

    private async void OnTvSave(object sender, RoutedEventArgs e)
    {
        if (_tvKeys is not { } keys || TvNetwork.SelectedItem is not TvAddress lan || _tvSaving) return;
        _tvSaving = true;
        RenderTv();
        try
        {
            var picker = new FileSavePicker { SuggestedFileName = "wg0" };
            picker.FileTypeChoices.Add("WireGuard", new List<string> { ".conf" });
            picker.DefaultFileExtension = ".conf";
            WinRT.Interop.InitializeWithWindow.Initialize(picker, Hwnd);
            var file = await picker.PickSaveFileAsync();
            if (file == null || _tvKeys != keys) return;
            var profile = $"[Interface]\nPrivateKey = {keys.ClientPrivate}\nAddress = 10.13.38.2/32\nDNS = 10.13.37.1\n\n" +
                $"[Peer]\nPublicKey = {keys.ServerPublic}\nEndpoint = {lan.Address}:51820\nAllowedIPs = 0.0.0.0/0\nPersistentKeepalive = 25\n";
            await Windows.Storage.FileIO.WriteBytesAsync(file, Encoding.UTF8.GetBytes(profile));
            _tvMessage = "TvSaved";
        }
        catch (Exception) { _tvMessage = "TvSaveFailed"; }
        finally { _tvSaving = false; RenderTv(); }
    }
}
