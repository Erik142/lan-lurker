import React, { useState, useEffect } from 'react';
import './App.css';

interface Host {
  ip: string;
  mac: string;
  vendor: string;
  uptime: number;
}

function formatUptime(seconds: number): string {
  if (seconds < 60) {
    return `${seconds}s`;
  }
  const minutes = Math.floor(seconds / 60);
  const remainingSeconds = seconds % 60;
  if (minutes < 60) {
    return `${minutes}m ${remainingSeconds}s`;
  }
  const hours = Math.floor(minutes / 60);
  const remainingMinutes = minutes % 60;
  return `${hours}h ${remainingMinutes}m`;
}

function App() {
  const [hosts, setHosts] = useState<Host[]>([]);
  const [searchTerm, setSearchTerm] = useState('');
  const [sortOrder, setSortOrder] = useState<'asc' | 'desc'>('desc');

  useEffect(() => {
    const eventSource = new EventSource("/api/events");

    eventSource.onmessage = (event) => {
      const newHosts = JSON.parse(event.data);
      setHosts(newHosts);
    };

    eventSource.onerror = (err) => {
      console.error("EventSource failed:", err);
      eventSource.close();
    };

    return () => {
      eventSource.close();
    };
  }, []);

  const filteredHosts = hosts.filter((host) => {
    const lowerCaseSearchTerm = searchTerm.toLowerCase();
    return (
      host.mac.toLowerCase().includes(lowerCaseSearchTerm) ||
      host.vendor.toLowerCase().includes(lowerCaseSearchTerm)
    );
  });

  const sortedHosts = [...filteredHosts].sort((a, b) => {
    if (sortOrder === 'asc') {
      if (a.uptime !== b.uptime) {
        return a.uptime - b.uptime;
      }
      return a.mac.localeCompare(b.mac);
    }
    if (b.uptime !== a.uptime) {
      return b.uptime - a.uptime;
    }
    return a.mac.localeCompare(b.mac);
  });

  const toggleSortOrder = () => {
    setSortOrder(sortOrder === 'asc' ? 'desc' : 'asc');
  };

  return (
    <div className="container mt-4">
      <h1 className="mb-4">LAN-Lurker</h1>
      <input
        type="text"
        className="form-control mb-4"
        placeholder="Search by MAC or Vendor..."
        value={searchTerm}
        onChange={(e) => setSearchTerm(e.target.value)}
      />
      <table className="table table-striped table-bordered">
        <thead className="thead-dark">
          <tr>
            <th>IP Address</th>
            <th>MAC Address</th>
            <th>Vendor</th>
            <th onClick={toggleSortOrder} style={{ cursor: 'pointer' }}>
              Uptime {sortOrder === 'asc' ? '▲' : '▼'}
            </th>
          </tr>
        </thead>
        <tbody>
          {sortedHosts.length > 0 ? (
            sortedHosts.map((host) => (
              <tr key={host.mac}>
                <td>{host.ip}</td>
                <td>{host.mac}</td>
                <td>{host.vendor}</td>
                <td>{formatUptime(host.uptime)}</td>
              </tr>
            ))
          ) : (
            <tr>
              <td colSpan={4} className="text-center">
                {hosts.length === 0 ? 'Scanning for hosts...' : 'No matching hosts found.'}
              </td>
            </tr>
          )}
        </tbody>
      </table>
    </div>
  );
}

export default App;